package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

const (
	a11yName                         = "org.a11y.Bus"
	a11yStatus                       = "org.a11y.Status"
	a11yPath         dbus.ObjectPath = "/org/a11y/bus"
	registryName                     = "org.a11y.atspi.Registry"
	accessiblePrefix                 = "/org/a11y/atspi/accessible/"
	focusedSignal                    = "org.a11y.atspi.Event.Object.StateChanged"
	// Positions in the AT-SPI StateSet array of two uint32 words.
	atspiEditable = 7
	atspiFocused  = 12
)

type a11yAddress struct{ addr string }

func (a a11yAddress) GetAddress() (string, *dbus.Error) { return a.addr, nil }

type focusEvent struct {
	node, sender     string
	path             dbus.ObjectPath
	gained, editable bool
}
type focusService struct {
	conn    *dbus.Conn
	reg     *exec.Cmd
	regDone <-chan error
	appID   atomic.Uint32
	events  chan focusEvent
	cancel  context.CancelFunc
}

func (f *focusService) close() {
	f.cancel()
	f.conn.Close()
	if f.reg != nil {
		stopChild(f.reg, f.regDone)
	}
}

func accessibilityEnv(base []string, tmp string) []string {
	return append(append([]string{}, base...), "AT_SPI_BUS_ADDRESS=unix:path="+filepath.Join(tmp, "bus"))
}
func startFocusService(ctx context.Context, root, focusRoot, tmp string, env []string) (*focusService, error) {
	if focusRoot == "" || !safePath(focusRoot) {
		return nil, errors.New("private AT-SPI runtime missing")
	}
	addr := "unix:path=" + filepath.Join(tmp, "bus")
	c, e := dbus.Connect(addr, dbus.WithAuth(dbus.AuthExternal(strconv.Itoa(os.Getuid()))))
	if e != nil {
		return nil, e
	}
	fc, cancel := context.WithCancel(ctx)
	f := &focusService{conn: c, events: make(chan focusEvent, 24), cancel: cancel}
	ready := false
	defer func() {
		if !ready {
			f.close()
		}
	}()
	_, e = prop.Export(c, a11yPath, prop.Map{a11yStatus: {"IsEnabled": {Value: true, Emit: prop.EmitConst}, "ScreenReaderEnabled": {Value: false, Emit: prop.EmitConst}}})
	if e != nil {
		return nil, e
	}
	if e = c.Export(a11yAddress{addr}, a11yPath, a11yName); e != nil {
		return nil, e
	}
	own, e := c.RequestName(a11yName, dbus.NameFlagDoNotQueue)
	if e != nil || own != dbus.RequestNameReplyPrimaryOwner {
		return nil, errors.New("could not register private AT-SPI status service")
	}
	reg := startArm(root, filepath.Join(focusRoot, "at-spi2-registryd"))
	found := false
	for i, a := range reg.Args {
		if a == "--library-path" && i+1 < len(reg.Args) {
			reg.Args[i+1] += ":" + focusRoot
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New("cannot set scoped AT-SPI libraries")
	}
	f.regDone, e = child(reg, accessibilityEnv(env, tmp), tmp)
	if e != nil {
		return nil, e
	}
	f.reg = reg
	limit, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	for {
		if limit.Err() != nil {
			return nil, errors.New("private AT-SPI registry did not start")
		}
		var has bool
		if c.BusObject().CallWithContext(limit, "org.freedesktop.DBus.NameHasOwner", 0, registryName).Store(&has) == nil && has {
			break
		}
		select {
		case e := <-f.regDone:
			return nil, fmt.Errorf("private AT-SPI registry stopped: %v", e)
		case <-limit.Done():
		case <-time.After(45 * time.Millisecond):
		}
	}
	signals := make(chan *dbus.Signal, 24)
	c.Signal(signals)
	// Match only focus notifications. Text-change signals can contain message
	// contents and must never be subscribed to, queried, printed or retained.
	e = c.AddMatchSignalContext(limit, dbus.WithMatchInterface("org.a11y.atspi.Event.Object"), dbus.WithMatchMember("StateChanged"), dbus.WithMatchArg(0, "focused"))
	if e != nil {
		return nil, e
	}
	go f.watch(fc, signals)
	ready = true
	return f, nil
}

func (f *focusService) watch(ctx context.Context, signals <-chan *dbus.Signal) {
	for {
		select {
		case <-ctx.Done():
			return
		case s, ok := <-signals:
			if !ok {
				return
			}
			if s == nil || s.Name != focusedSignal || !strings.HasPrefix(string(s.Path), accessiblePrefix) || !strings.HasPrefix(s.Sender, ":") || len(s.Body) < 2 {
				continue
			}
			topic, _ := s.Body[0].(string)
			detail, ok := s.Body[1].(int32)
			if !ok || topic != "focused" || (detail != 0 && detail != 1) {
				continue
			}
			app := f.appID.Load()
			if app == 0 {
				continue
			}
			q, cancel := context.WithTimeout(ctx, 425*time.Millisecond)
			var pid uint32
			e := f.conn.BusObject().CallWithContext(q, "org.freedesktop.DBus.GetConnectionUnixProcessID", 0, s.Sender).Store(&pid)
			if e != nil || pid != app {
				cancel()
				continue
			}
			fEvent := focusEvent{node: s.Sender + string(s.Path), sender: s.Sender, path: s.Path, gained: detail == 1}
			if fEvent.gained {
				var state []uint32
				e = f.conn.Object(s.Sender, s.Path).CallWithContext(q, "org.a11y.atspi.Accessible.GetState", 0).Store(&state)
				if e != nil || !hasATSPIState(state, atspiFocused) {
					cancel()
					continue
				}
				fEvent.editable = hasATSPIState(state, atspiEditable)
			}
			cancel()
			select {
			case f.events <- fEvent:
			case <-ctx.Done():
				return
			}
		}
	}
}
func hasATSPIState(state []uint32, bit uint) bool {
	word := int(bit / 32)
	return word < len(state) && state[word]&(1<<(bit%32)) != 0
}
