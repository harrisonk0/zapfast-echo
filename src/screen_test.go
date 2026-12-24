package main

import (
	"context"
	"encoding/json"
	"github.com/godbus/dbus/v5"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type recording struct {
	mu     sync.Mutex
	latest []byte
	frames int
}

func (r *recording) close() {}
func (r *recording) render(b []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.latest == nil {
		r.latest = make([]byte, len(b))
	}
	copy(r.latest, b)
	r.frames++
	return nil
}
func (r *recording) save(f string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < len(r.latest); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = r.latest[i+2], r.latest[i+1], r.latest[i], 255
	}
	fp, e := os.Create(f)
	if e != nil {
		return e
	}
	defer fp.Close()
	return png.Encode(fp, m)
}
func TestPackagedOfflinePanelSession(t *testing.T) {
	root := os.Getenv("ZAP_TEST_RUNTIME")
	qemu := os.Getenv("ZAP_TEST_QEMU")
	out := os.Getenv("ZAP_TEST_OUT")
	if root == "" || qemu == "" || out == "" {
		t.Skip("requires offline emulation lab")
	}
	envs := startArm
	help := installHelper
	defer func() { startArm = envs; installHelper = help }()
	var appCmd *exec.Cmd
	startArm = func(root, app string, v ...string) *exec.Cmd {
		arm := armCommand(root, app, v...)
		cmd := exec.Command(qemu, append([]string{"-cpu", "cortex-a53"}, arm.Args...)...)
		if fixture := os.Getenv("ZAP_TEST_PAIR"); app == "app/zapfast" && fixture != "" {
			self, err := os.Executable()
			if err != nil {
				panic(err)
			}
			cmd = exec.Command(self, "-test.run=^TestPaintPairFixture$", "--", fixture)
		}
		if app == "app/zapfast" {
			appCmd = cmd
		}
		return cmd
	}
	installHelper = func(dst, ex string) error {
		arm := armCommand(root, "usr/bin/"+filepath.Base(dst))
		cmd := "#!/bin/sh\nexec " + qemu
		for _, s := range arm.Args {
			cmd += " '" + s + "'"
		}
		return os.WriteFile(dst, []byte(cmd+" \"$@\"\n"), 0700)
	}
	a := &api{rx: make(chan packet, 256)}
	dst := &recording{}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	ch := make(chan error, 1)
	state := t.TempDir()
	legacy := filepath.Join(state, "data", "keyrings")
	if err := os.MkdirAll(legacy, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "login.keyring"), []byte("legacy-cannot-be-used"), 0600); err != nil {
		t.Fatal(err)
	}
	if payload := os.Getenv("ZAP_TEST_FOCUS"); payload != "" {
		if _, err := extractBundle(state, "focus-0.22.2-3", payload, false); err != nil {
			t.Fatal(err)
		}
	}
	if payload := os.Getenv("ZAP_TEST_KEYBOARD"); payload != "" {
		if _, err := extractBundle(state, keyboardCache, payload, false); err != nil {
			t.Fatal(err)
		}
	}
	useTestCache(t)
	go func() { ch <- screenWithTarget(ctx, a, root, state, dst) }()
	until := time.After(25 * time.Second)
	for {
		dst.mu.Lock()
		ok := dst.frames >= 2
		dst.mu.Unlock()
		if ok {
			break
		}
		select {
		case e := <-ch:
			t.Fatalf("screen startup: %v", e)
		case <-until:
			t.Fatal("no panel frames")
		case <-time.After(100 * time.Millisecond):
		}
	}
	waitDisplay := func(wantKeyboard bool) {
		t.Helper()
		deadline := time.Now().Add(14 * time.Second)
		for time.Now().Before(deadline) {
			dst.mu.Lock()
			point := (450*width + 3) * 4
			ready := len(dst.latest) > point+2 && dst.latest[point] == tapBG.B && dst.latest[point+1] == tapBG.G && dst.latest[point+2] == tapBG.R
			dst.mu.Unlock()
			if ready == wantKeyboard {
				return
			}
			select {
			case e := <-ch:
				t.Fatalf("panel stopped: %v", e)
			case <-time.After(100 * time.Millisecond):
			}
		}
		_ = dst.save(filepath.Join(out, "zapfast-echotap-debug.png"))
		t.Fatalf("Echo Tap visibility did not reach %t", wantKeyboard)
	}
	send := func(ev string, v any) { p, _ := json.Marshal(v); a.rx <- packet{Event: ev, Data: p} }
	press := func(x, y int) {
		send("panel.touch", contact{X: x, Y: y, Phase: "down"})
		send("panel.touch", contact{X: x, Y: y, Phase: "up"})
	}
	waitToolbar := func() {
		t.Helper()
		deadline := time.After(24 * time.Second)
		for {
			dst.mu.Lock()
			ready := len(dst.latest) > 0 && dst.latest[(3*width+920)*4] == 0x64
			dst.mu.Unlock()
			if ready {
				return
			}
			select {
			case e := <-ch:
				t.Fatalf("panel did not reach unpaired screen: %v", e)
			case <-deadline:
				t.Fatal("toolbar did not appear")
			case <-time.After(90 * time.Millisecond):
			}
		}
	}
	waitToolbar()
	if os.Getenv("ZAP_TEST_PAIR") != "" {
		waitFit := func(want bool) {
			t.Helper()
			deadline := time.After(18 * time.Second)
			for {
				dst.mu.Lock()
				fit := false
				qrSeen := false
				if len(dst.latest) > 0 {
					qrSeen = pairingGraphic(dst.latest)
					for y := 12; y < 27; y++ {
						for x := 640; x < 661; x++ {
							if dst.latest[4*(y*width+x)] > 210 {
								fit = true
							}
						}
					}
				}
				dst.mu.Unlock()
				if qrSeen && fit == want {
					return
				}
				select {
				case e := <-ch:
					t.Fatalf("pairing view closed: %v", e)
				case <-deadline:
					_ = dst.save(filepath.Join(out, "pair-debug.png"))
					t.Fatalf("pairing did not reach fit=%t", want)
				case <-time.After(90 * time.Millisecond):
				}
			}
		}
		waitFit(true)
		time.Sleep(2 * time.Second)
		if err := dst.save(filepath.Join(out, "zapfast-pair-fitted.png")); err != nil {
			t.Fatal(err)
		}
		press(690, 22)
		waitFit(false)
		time.Sleep(time.Second)
		if err := dst.save(filepath.Join(out, "zapfast-pair-normal.png")); err != nil {
			t.Fatal(err)
		}
		press(690, 22)
		waitFit(true)
		send("panel.state", args{"active": false, "reason": "preempted"})
		select {
		case err := <-ch:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("pairing view failed to release panel")
		}
		return
	}
	waitDisplay(false)
	if os.Getenv("ZAP_TEST_FOCUS") != "" {
		if appCmd == nil {
			t.Fatal("missing launched client")
		}
		var addr string
		for _, v := range appCmd.Env {
			if strings.HasPrefix(v, "AT_SPI_BUS_ADDRESS=") {
				addr = strings.TrimPrefix(v, "AT_SPI_BUS_ADDRESS=")
			}
		}
		if addr == "" {
			t.Fatal("AT-SPI registry was not provided to the client")
		}
		conn, err := dbus.Connect(addr)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		reg := conn.Object(registryName, dbus.ObjectPath("/org/a11y/atspi/accessible/root"))
		deadline := time.Now().Add(10 * time.Second)
		registered := false
		for time.Now().Before(deadline) {
			var children []struct {
				Sender string
				Path   dbus.ObjectPath
			}
			if reg.Call("org.a11y.atspi.Accessible.GetChildren", 0).Store(&children) == nil {
				for _, child := range children {
					var pid uint32
					if conn.BusObject().Call("org.freedesktop.DBus.GetConnectionUnixProcessID", 0, child.Sender).Store(&pid) == nil && pid == uint32(appCmd.Process.Pid) {
						registered = true
						break
					}
				}
			}
			if registered {
				break
			}
			time.Sleep(90 * time.Millisecond)
		}
		if !registered {
			t.Fatal("real ZapFast AccessKit root did not register on private AT-SPI")
		}
		checkSyntheticFocus(t, ctx, conn, addr)
	}
	if _, e := os.Stat(filepath.Join(state, profileName, "data", "keyrings", "login.keyring")); e != nil {
		t.Fatal(e)
	}
	if e := dst.save(filepath.Join(out, "zapfast-package-real-client.png")); e != nil {
		t.Fatal(e)
	}
	press(867, 22)
	waitDisplay(true)
	time.Sleep(1800 * time.Millisecond)
	if e := dst.save(filepath.Join(out, "zapfast-package-typing.png")); e != nil {
		t.Fatal(e)
	}
	press(150, 311)
	press(867, 22)
	waitDisplay(false)
	time.Sleep(1800 * time.Millisecond)
	if e := dst.save(filepath.Join(out, "zapfast-package-typing-closed.png")); e != nil {
		t.Fatal(e)
	}

	send("panel.state", args{"active": false, "reason": "preempted"})
	select {
	case e := <-ch:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(7 * time.Second):
		t.Fatal("did not yield panel after preemption")
	}
	dst.mu.Lock()
	dst.latest = nil
	dst.mu.Unlock()
	useTestCache(t)
	go func() { ch <- screenWithTarget(ctx, a, root, state, dst) }()
	waitToolbar()
	waitDisplay(false)
	send("panel.state", args{"active": false, "reason": "preempted"})
	select {
	case err := <-ch:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(7 * time.Second):
		t.Fatal("second launch did not release panel")
	}
	b, err := os.ReadFile(filepath.Join(legacy, "login.keyring"))
	if err != nil || string(b) != "legacy-cannot-be-used" {
		t.Fatal("the old keyring was accessed or changed")
	}
}
func TestFramebufferRotation(t *testing.T) {
	w, h := height, width
	dst := framebuf{v: fbVar{W: uint32(w), H: uint32(h), Red: [3]uint32{16, 8, 0}, Green: [3]uint32{8, 8, 0}, Blue: [3]uint32{0, 8, 0}}, rotation: 90, pitch: w * 4, scratch: make([]byte, w*h*4), mem: make([]byte, w*h*4)}
	src := make([]byte, width*height*4)
	src[2] = 255
	src[(width-1)*4+1] = 255
	src[(height-1)*width*4] = 255
	if e := dst.render(src); e != nil {
		t.Fatal(e)
	}
	if dst.mem[(w-1)*4+2] != 255 || dst.mem[((h-1)*w+(w-1))*4+1] != 255 || dst.mem[0] != 255 {
		t.Fatal("incorrect panel corner transform")
	}
}

type fakeEditable struct{}

func (fakeEditable) GetState() ([]uint32, *dbus.Error) {
	return []uint32{1<<atspiEditable | 1<<atspiFocused, 0}, nil
}

func checkSyntheticFocus(t *testing.T, ctx context.Context, conn *dbus.Conn, addr string) {
	t.Helper()
	peer, err := dbus.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	testCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	signals := make(chan *dbus.Signal, 5)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)
	if err = conn.AddMatchSignal(dbus.WithMatchInterface("org.a11y.atspi.Event.Object"), dbus.WithMatchMember("StateChanged"), dbus.WithMatchArg(0, "focused")); err != nil {
		t.Fatal(err)
	}
	f := focusService{conn: conn, events: make(chan focusEvent, 5)}
	f.appID.Store(uint32(os.Getpid()))
	go f.watch(testCtx, signals)
	path := dbus.ObjectPath(accessiblePrefix + "synthetic")
	if err = peer.Export(fakeEditable{}, path, "org.a11y.atspi.Accessible"); err != nil {
		t.Fatal(err)
	}
	if err = peer.Emit(path, focusedSignal, "focused", int32(1), int32(0), dbus.MakeVariant(int32(0)), map[string]dbus.Variant{}); err != nil {
		t.Fatal(err)
	}
	select {
	case f := <-f.events:
		if !f.gained || !f.editable {
			t.Fatal("valid editable focus was not recognized")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no metadata-only focus event")
	}
}
