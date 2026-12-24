package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEchoTapNativePanel(t *testing.T) {
	dict := os.Getenv("ZAP_ECHO_TEST_DICTIONARY")
	if dict == "" {
		t.Skip("requires the native Xvfb test fixture and British dictionary")
	}
	t.Setenv("NO_AT_BRIDGE", "0")
	state, root := t.TempDir(), t.TempDir()
	if e := os.MkdirAll(filepath.Join(root, "usr"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink("/usr/share", filepath.Join(root, "usr", "share")); e != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(filepath.Join(state, keyboardCache), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(dict, filepath.Join(state, keyboardCache, "en-GB.txt")); e != nil {
		t.Fatal(e)
	}
	f, e := filepath.Abs("../scripts/native-input-fixture.py")
	if e != nil {
		t.Fatal(e)
	}
	status := filepath.Join(state, "test-status.json")
	oldExec, oldHelper := startArm, installHelper
	defer func() { startArm, installHelper = oldExec, oldHelper }()
	startArm = func(root, app string, v ...string) *exec.Cmd {
		switch filepath.Base(app) {
		case "at-spi2-registryd":
			return exec.Command("/bin/sh", "-c", "exec /usr/libexec/at-spi2-registryd", "--library-path", "/unused")
		case "zapfast":
			return exec.Command("/usr/bin/python3", f, status)
		default:
			return exec.Command("/usr/bin/"+filepath.Base(app), v...)
		}
	}
	installHelper = func(dst, _ string) error { return os.Symlink("/usr/bin/"+filepath.Base(dst), dst) }
	a := &api{rx: make(chan packet, 128)}
	dst := &recording{}
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Second)
	defer cancel()
	session := make(chan error, 1)
	useTestCache(t)
	go func() { session <- screenWithTarget(ctx, a, root, state, dst) }()
	defer func() {
		cancel()
		select {
		case err := <-session:
			if err != nil {
				t.Errorf("panel: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("panel failed to end")
		}
	}()
	type snapshot struct {
		Message, Password string
		Count             int
		ProtectedReads    int
	}
	read := func() snapshot {
		var s snapshot
		if b, e := os.ReadFile(status); e == nil {
			json.Unmarshal(b, &s)
		}
		return s
	}
	var await = func(note string, ok func() bool) {
		t.Helper()
		end := time.Now().Add(4 * time.Second)
		for time.Now().Before(end) {
			if ok() {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatalf("%s; fixture status %+v", note, read())
	}
	pix := func(x, y int, bgr []byte) bool {
		dst.mu.Lock()
		defer dst.mu.Unlock()
		i := (y*width + x) * 4
		return len(dst.latest) > i+2 && dst.latest[i] == bgr[0] && dst.latest[i+1] == bgr[1] && dst.latest[i+2] == bgr[2]
	}
	visible := func() bool { return pix(3, 450, []byte{tapBG.B, tapBG.G, tapBG.R}) }
	correction := func() bool { return pix(25, 240, []byte{tapGreen.B, tapGreen.G, tapGreen.R}) }
	await("fixture or controller toolbar did not start", func() bool { _, e := os.Stat(status); return e == nil && pix(3, 2, []byte{0x32, 0x2c, 0x12}) })
	emit := func(event string, data any) {
		b, e := json.Marshal(data)
		if e != nil {
			t.Fatal(e)
		}
		a.rx <- packet{Event: event, Data: b}
	}
	phase := func(s string, id, x, y int) { emit("panel.touch", contact{Phase: s, ID: id, X: x, Y: y}) }
	tap := func(x, y int) { phase("down", 0, x, y); phase("up", 0, x, y); time.Sleep(75 * time.Millisecond) }
	check := func(msg string) {
		t.Helper()
		await("unexpected focused message input", func() bool { return read().Message == msg })
	}
	letter := map[byte][2]int{'t': {432, 302}, 'e': {244, 302}, 'h': {572, 352}, 'c': {339, 400}, 'o': {808, 302}, 'l': {854, 353}}
	typeWord := func(s string) {
		for i := range len(s) {
			pt, ok := letter[s[i]]
			if !ok {
				t.Fatal("unknown test key")
			}
			tap(pt[0], pt[1])
		}
	}
	tap(55, 108)
	await("automatic keyboard didn't appear after real editable focus", visible)
	typeWord("teh")
	check("teh")
	await("live correction was not drawn", correction)
	if out := os.Getenv("ZAP_ECHO_TEST_SCREENSHOT"); out != "" {
		if err := dst.save(out); err != nil {
			t.Fatal(err)
		}
	}
	tap(485, 454)
	check("the ")
	typeWord("colo")
	check("the colo")
	tap(120, 252)
	check("the colour ")
	if read().Count != 1 {
		t.Fatalf("keyboard leaked touches into fixture: %+v", read())
	}
	tap(54, 453) // symbols, then Left moves the caret into the existing message
	for i := 0; i < 7; i++ {
		tap(150, 453)
	}
	tap(54, 453)
	typeWord("teh")
	tap(470, 453)
	check("the teh colour ")
	tap(850, 111)
	phase("down", 4, 849, 405)
	await("backspace didn't start", func() bool { return len(read().Message) < len("the teh colour ") })
	time.Sleep(630 * time.Millisecond)
	phase("cancel", 4, -1, -1)
	time.Sleep(190 * time.Millisecond)
	after := read().Message
	if len(after) > len("the teh colour ")-3 {
		t.Fatalf("hold didn't repeatedly backspace: %q", after)
	}
	time.Sleep(290 * time.Millisecond)
	if read().Message != after {
		t.Fatal("repeat persisted after cancel")
	}
	tap(55, 183)
	await("password typing keyboard did not show", visible)
	typeWord("teh")
	tap(475, 453)
	await("password typing changed or was redirected", func() bool { return read().Password == "teh " })
	if correction() || read().ProtectedReads != 0 {
		t.Fatal("password field showed correction bar or its cursor metadata was requested")
	}
	if !strings.HasPrefix(read().Message, "the teh ") {
		t.Fatalf("password touch reached the message: %q", read().Message)
	}
	tap(900, 18)
	await("toolbar did not hide the keyboard", func() bool { return !visible() })
	if read().Password != "teh " {
		t.Fatal("toolbar touch leaked to field")
	}
	emit("panel.state", map[string]any{"active": false, "reason": "fixture preemption"})
}
