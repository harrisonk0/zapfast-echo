package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const privateUser = "zapfast"

var errPanelEnded = errors.New("panel preempted during private service startup")

// These are bundled-process NSS lookup data, not accounts. The UID/GID remain
// the real ones granted by TECHO5 and used by D-Bus EXTERNAL / SO_PEERCRED.
func writePrivateIdentity(tmp, state string) error {
	home := filepath.Join(state, "home")
	uid, gid := os.Getuid(), os.Getgid()
	passwd := fmt.Sprintf("%s:x:%d:%d:ZapFast:%s:/sbin/nologin\n", privateUser, uid, gid, home)
	group := fmt.Sprintf("%s:x:%d:\n", privateUser, gid)
	if err := os.WriteFile(filepath.Join(tmp, "passwd"), []byte(passwd), 0600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(tmp, "group"), []byte(group), 0600)
}

// A bounded authenticated query of the bundled private bus.
func busAnswer(ctx context.Context, root, tmp string, env []string, dest, path, method string, params ...string) (string, error) {
	callctx, cancel := context.WithTimeout(ctx, 1400*time.Millisecond)
	defer cancel()
	argv := append([]string{"--bus=unix:path=" + filepath.Join(tmp, "bus"), "--print-reply", "--reply-timeout=900", "--dest=" + dest, path, method}, params...)
	cmd := startArm(root, "usr/bin/dbus-send", argv...)
	cmd.Dir = tmp
	cmd.Env = env
	rd, wr, e := os.Pipe()
	if e != nil {
		return "", e
	}
	defer rd.Close()
	cmd.Stdout = wr
	if e = cmd.Start(); e != nil {
		wr.Close()
		return "", e
	}
	wr.Close()
	type answer struct {
		body []byte
		err  error
	}
	result := make(chan answer, 1)
	go func() {
		b, e := io.ReadAll(io.LimitReader(rd, 128<<10))
		if e != nil {
			cmd.Process.Kill()
		}
		w := cmd.Wait()
		if e == nil {
			e = w
		}
		result <- answer{b, e}
	}()
	select {
	case r := <-result:
		return string(r.body), r.err
	case <-callctx.Done():
		cmd.Process.Kill()
		<-result
		return "", callctx.Err()
	}
}

func probePrivateBus(ctx context.Context, root, tmp string, env []string) error {
	return waitProbe(ctx, "private D-Bus did not accept an EXTERNAL-authenticated call", func() bool {
		_, e := busAnswer(ctx, root, tmp, env, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus.GetId")
		return e == nil
	})
}

func probeUnlockedKeyring(ctx context.Context, root, tmp string, env []string) error {
	const svc = "org.freedesktop.secrets"
	return waitProbe(ctx, "the local keyring did not expose an unlocked Secret Service collection; the local archive was not opened", func() bool {
		// Checking the service method proves the actual Secret Service provider is listening,
		// not just that it acquired a D-Bus well-known name. Only the default collection is
		// accepted: that's the one the stock ZapFast Secret Service adapter opens.
		out, e := busAnswer(ctx, root, tmp, env, svc, "/org/freedesktop/secrets", "org.freedesktop.Secret.Service.ReadAlias", "string:default")
		if e != nil {
			return false
		}
		coll := objectPath(out)
		if coll == "" {
			return false
		}
		out, e = busAnswer(ctx, root, tmp, env, svc, coll, "org.freedesktop.DBus.Properties.Get", "string:org.freedesktop.Secret.Collection", "string:Locked")
		if e != nil {
			return false
		}
		for _, s := range strings.Split(out, "\n") {
			if strings.Join(strings.Fields(s), " ") == "variant boolean false" {
				return true
			}
		}
		return false
	})
}

func objectPath(out string) string {
	for _, s := range strings.Split(out, "\n") {
		f := strings.Fields(s)
		if len(f) != 3 || f[0] != "object" || f[1] != "path" {
			continue
		}
		p := strings.Trim(f[2], "\"")
		if !strings.HasPrefix(p, "/org/freedesktop/secrets/collection/") || strings.ContainsFunc(p, func(r rune) bool {
			return !(r == '/' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
		}) {
			return ""
		}
		return p
	}
	return ""
}

func waitProbe(ctx context.Context, timeoutMessage string, call func() bool) error {
	for ctx.Err() == nil {
		if call() {
			return nil
		}
		select {
		case <-ctx.Done():
		case <-time.After(130 * time.Millisecond):
		}
	}
	return errors.New(timeoutMessage)
}

func waitPrivate(ctx context.Context, a *api, db, key <-chan error, probe func(context.Context) error) error {
	deadline, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- probe(deadline) }()
	for {
		select {
		case err := <-result:
			return err
		case <-ctx.Done():
			cancel()
			<-result
			return ctx.Err()
		case e := <-db:
			cancel()
			<-result
			return fmt.Errorf("D-Bus stopped during startup: %v", e)
		case e := <-key:
			cancel()
			<-result
			return fmt.Errorf("keyring stopped during startup: %v", e)
		case p, ok := <-a.rx:
			if !ok {
				cancel()
				<-result
				return io.EOF
			}
			if p.Event == "panel.state" {
				var state struct{ Active bool }
				if json.Unmarshal(p.Data, &state) == nil && !state.Active {
					cancel()
					<-result
					return errPanelEnded
				}
			}
		}
	}
}
