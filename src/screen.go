package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const width, height = 960, 480

type target interface {
	render([]byte) error
	close()
}

var startArm = armCommand
var installHelper = func(dst, ex string) error { return os.Symlink(ex, dst) }

func screen(ctx context.Context, a *api, root, state string, l lease) error {
	dst, e := panelTarget(l)
	if e != nil {
		return e
	}
	defer dst.close()
	return screenWithTarget(ctx, a, root, state, dst)
}

func screenWithTarget(ctx context.Context, a *api, root, state string, dst target) error {
	if !safePath(root) || !safePath(state) {
		return errors.New("unexpected runtime path")
	}
	tmp, e := newScratch()
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	cache, e := cacheDir(os.Getenv("TECHO5_ADDON_TMP"))
	if e != nil {
		return e
	}
	profile := filepath.Join(state, profileName)
	if e = privateDir(profile); e != nil {
		return e
	}
	if e = writePrivateIdentity(tmp, profile); e != nil {
		return e
	}
	helper := filepath.Join(tmp, "helper")
	if e = os.Mkdir(helper, 0700); e != nil {
		return e
	}
	ex, e := os.Executable()
	if e != nil {
		return e
	}
	for _, name := range []string{"xkbcomp", "fc-match"} {
		if e = installHelper(filepath.Join(helper, name), ex); e != nil {
			return e
		}
	}
	for _, d := range []string{"home", "config", "data"} {
		if e = privateDir(filepath.Join(profile, d)); e != nil {
			return e
		}
	}
	auth := filepath.Join(tmp, "auth")
	if e = writeAuth(auth); e != nil {
		return e
	}
	if e = os.Setenv("XAUTHORITY", auth); e != nil {
		return e
	}
	defer os.Unsetenv("XAUTHORITY")
	xkb := filepath.Join(root, "usr/share/X11/xkb")
	font := "<?xml version=\"1.0\"?><fontconfig><dir>" + filepath.Join(root, "usr/share/fonts/truetype/dejavu") + "</dir><cachedir>" + filepath.Join(cache, "fontconfig") + "</cachedir></fontconfig>"
	if e = os.WriteFile(filepath.Join(tmp, "fonts.conf"), []byte(font), 0600); e != nil {
		return e
	}
	bus := `<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN" "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd"><busconfig><type>session</type><listen>unix:path=` + filepath.Join(tmp, "bus") + `</listen><auth>EXTERNAL</auth><policy context="default"><allow send_destination="*"/><allow receive_sender="*"/><allow own="*"/></policy></busconfig>`
	if e = os.WriteFile(filepath.Join(tmp, "bus.conf"), []byte(bus), 0600); e != nil {
		return e
	}
	rd, wr, e := os.Pipe()
	if e != nil {
		return e
	}
	defer rd.Close()
	rootEnv := envPairs(root, profile, tmp, cache, "", auth)
	server := startArm(root, "usr/bin/Xvfb", "-displayfd", "3", "-nolisten", "tcp", "-noreset", "-auth", auth, "-screen", "0", "960x480x24", "-xkbdir", xkb, "-fp", filepath.Join(root, "usr/share/fonts/X11/misc"))
	server.ExtraFiles = []*os.File{wr}
	srv, e := child(server, rootEnv, tmp)
	wr.Close()
	if e != nil {
		return e
	}
	defer stopChild(server, srv)
	rd.SetReadDeadline(time.Now().Add(15 * time.Second))
	nb, e := io.ReadAll(io.LimitReader(rd, 12))
	if e != nil {
		return e
	}
	num := strings.TrimSpace(string(nb))
	if num == "" || strings.ContainsFunc(num, func(r rune) bool { return r < '0' || r > '9' }) {
		return errors.New("Xvfb did not allocate a display")
	}
	display := ":" + num
	env := envPairs(root, profile, tmp, cache, display, auth)
	xc, e := xgb.NewConnDisplay(display)
	if e != nil {
		return e
	}
	defer xc.Close()
	if e = xtest.Init(xc); e != nil {
		return e
	}
	setup := xproto.Setup(xc)
	sc := setup.DefaultScreen(xc)
	if sc.WidthInPixels != width || sc.HeightInPixels != height || sc.RootDepth != 24 || setup.ImageByteOrder != xproto.ImageOrderLSBFirst {
		return errors.New("unexpected X display format")
	}
	xwin := sc.Root
	db := startArm(root, "usr/bin/dbus-daemon", "--nofork", "--config-file="+filepath.Join(tmp, "bus.conf"))
	dbch, e := child(db, env, tmp)
	if e != nil {
		return e
	}
	defer stopChild(db, dbch)
	if e = waitPrivate(ctx, a, dbch, nil, func(q context.Context) error { return probePrivateBus(q, root, tmp, env) }); e != nil {
		if errors.Is(e, errPanelEnded) {
			return nil
		}
		return e
	}

	focus, focusErr := startFocusService(ctx, root, filepath.Join(state, "focus-0.22.2-3"), tmp, env)
	var focusEvents <-chan focusEvent
	if focusErr != nil {
		log.Printf("Text-focus detection unavailable; use the Keyboard button: %v", focusErr)
	} else {
		defer focus.close()
		focusEvents = focus.events
	}
	toolbar, e := newToolbar(xc, xwin)
	if e != nil {
		return e
	}
	defer toolbar.free()

	lexicon, _ := readTapLexicon(filepath.Join(state, keyboardCache, "en-GB.txt"))
	var keyboard *echoTap
	defer func() {
		if keyboard != nil {
			keyboard.close()
		}
	}()
	secret, e := profileSecret(profile)
	if e != nil {
		return e
	}
	defer clear(secret)
	key := startArm(root, "usr/bin/gnome-keyring-daemon", "--foreground", "--components=secrets", "--unlock")
	kr, kw, e := os.Pipe()
	if e != nil {
		return e
	}
	key.Stdin = kr
	keych, e := child(key, env, tmp)
	kr.Close()
	if e != nil {
		kw.Close()
		return e
	}
	defer stopChild(key, keych)
	_, e = kw.Write(secret)
	kw.Close()
	clear(secret)
	if e != nil {
		return e
	}
	if e = waitPrivate(ctx, a, dbch, keych, func(q context.Context) error { return probeUnlockedKeyring(q, root, tmp, env) }); e != nil {
		if errors.Is(e, errPanelEnded) {
			return nil
		}
		return e
	}
	app := startArm(root, "app/zapfast")
	appEnv := env
	if focus != nil {
		appEnv = accessibilityEnv(env, tmp)
	}
	appch, e := child(app, appEnv, tmp)
	if e != nil {
		return e
	}
	defer stopChild(app, appch)
	if focus != nil {
		focus.appID.Store(uint32(app.Process.Pid))
	}
	var activeFinger = -1
	var toolbarFinger = -1
	var toolbarTap int
	var appWindow xproto.Window
	var lastAppTouch, hideAt time.Time
	var editFocus focusEvent
	keyboardPinned := false
	fitQR, fitSeen, manualFit := false, false, false
	var lastQR time.Time
	var pairStable int
	var scanPairUntil time.Time

	showKeyboard := func() {
		if appWindow == 0 || keyboard != nil {
			return
		}
		if k, err := startEchoTap(xc, xwin, appWindow, lexicon, func() tapCursor { return focus.tapCursor(ctx, editFocus) }); err == nil {
			keyboard = k
		} else {
			log.Printf("Could not start touch keyboard: %v", err)
		}
	}
	hideKeyboard := func() {
		if keyboard != nil {
			keyboard.close()
			keyboard = nil
		}
		keyboardPinned = false
		hideAt = time.Time{}
	}
	setPairView := func(fit bool) {
		if appWindow == 0 || fit == fitQR {
			return
		}
		hideKeyboard()
		y, h := int32(toolbarHeight), uint32(height-toolbarHeight)
		if fit {
			y = -112
			h = 620
		}
		if er := xproto.ConfigureWindowChecked(xc, appWindow, xproto.ConfigWindowY|xproto.ConfigWindowHeight, []uint32{uint32(y), h}).Check(); er != nil {
			log.Printf("Could not resize the pairing view: %v", er)
			return
		}
		editFocus = focusEvent{}
		fitQR = fit
	}
	toggleKeyboard := func() {
		if fitQR {
			manualFit = true
			setPairView(false)
		}

		if keyboard != nil {
			hideKeyboard()
		} else {
			showKeyboard()
			keyboardPinned = keyboard != nil
		}
	}
	var prevX, prevY, startY int
	scroll := false
	tick := time.NewTicker(82 * time.Millisecond)
	defer tick.Stop()
	inject := func(kind, detail byte, x, y int) { xtest.FakeInput(xc, kind, detail, 0, xwin, int16(x), int16(y), 0) }
	for {
		select {
		case <-ctx.Done():
			return nil
		case e := <-srv:
			return fmt.Errorf("X display stopped: %v", e)
		case e := <-dbch:
			return fmt.Errorf("private session bus stopped: %v", e)
		case e := <-keych:
			return fmt.Errorf("archive keyring stopped: %v", e)
		case e := <-appch:
			if e != nil {
				return fmt.Errorf("ZapFast stopped: %v", e)
			}
			return nil
		case f := <-focusEvents:
			if appWindow == 0 || fitQR {
				editFocus = focusEvent{}
				continue
			}
			if f.gained && f.editable {
				if keyboard != nil && f.node != editFocus.node {
					keyboard.resetTyping()
				}
				editFocus = f
				hideAt = time.Time{}
				if time.Since(lastAppTouch) <= 1500*time.Millisecond {
					showKeyboard()
				}
			} else if (f.gained && !f.editable) || (f.node == editFocus.node && !f.gained) {
				editFocus = focusEvent{}
				if keyboard != nil {
					keyboard.resetTyping()
				}
				if !keyboardPinned {
					hideAt = time.Now().Add(240 * time.Millisecond)
				}
			}
		case now := <-tick.C:
			if keyboard != nil {
				keyboard.tick(now)
			}
			{
				if appWindow == 0 {
					if w, err := findAppWindow(xc, xwin); err == nil {
						if err = xproto.ConfigureWindowChecked(xc, w, xproto.ConfigWindowX|xproto.ConfigWindowY|xproto.ConfigWindowWidth|xproto.ConfigWindowHeight, []uint32{0, toolbarHeight, width, height - toolbarHeight}).Check(); err != nil {
							return err
						}
						if err = xproto.MapWindowChecked(xc, toolbar.win).Check(); err != nil {
							return err
						}
						if err = xproto.SetInputFocusChecked(xc, xproto.InputFocusPointerRoot, w, 0).Check(); err != nil {
							return err
						}
						appWindow = w
						scanPairUntil = time.Now().Add(90 * time.Second)
					}
				}
				if appWindow != 0 {
					if !hideAt.IsZero() && time.Now().After(hideAt) {
						hideKeyboard()
					}
					toolbar.paintToolbar(keyboard != nil, fitQR)
				}
			}

			r, e := xproto.GetImage(xc, xproto.ImageFormatZPixmap, xproto.Drawable(xwin), 0, 0, width, height, 0xffffffff).Reply()
			if e != nil {
				return e
			}
			if len(r.Data) != width*height*4 {
				return errors.New("unexpected display pixel buffer")
			}
			if appWindow != 0 && keyboard == nil && (fitQR || (!manualFit && time.Now().Before(scanPairUntil))) {
				if pairingGraphic(r.Data) {
					lastQR = time.Now()
					fitSeen = true
					pairStable++
					if !fitQR && pairStable >= 2 {
						setPairView(true)
					}
				} else {
					pairStable = 0
					if fitQR && fitSeen && time.Since(lastQR) > 5*time.Second {
						setPairView(false)
						fitSeen = false
					}
				}
			}
			if e = dst.render(r.Data); e != nil {
				return e
			}
		case event, ok := <-a.rx:
			if !ok {
				return io.EOF
			}
			switch event.Event {
			case "panel.state":
				var p struct {
					Active bool
					Reason string
				}
				if json.Unmarshal(event.Data, &p) == nil && !p.Active {
					return nil
				}
			case "panel.key":
				var p struct{ Key string }
				if json.Unmarshal(event.Data, &p) == nil && p.Key == "back" {
					toggleKeyboard()

				}
			case "panel.touch":
				var p contact
				if json.Unmarshal(event.Data, &p) != nil {
					continue
				}
				if p.X < 0 || p.X >= width || p.Y < 0 || p.Y >= height {
					// A lost/outside pointer must stop repeat even without an in-range release.
					if keyboard != nil && p.ID == keyboard.hold.id {
						p.Phase = "cancel"
						keyboard.touch(p, time.Now())
					}
					if p.ID == activeFinger {
						activeFinger = -1
					}
					if p.ID == toolbarFinger {
						toolbarFinger = -1
					}
					continue
				}
				if keyboard != nil {
					if p.ID == keyboard.hold.id {
						keyboard.touch(p, time.Now())
						continue
					}
					if p.Phase == "down" && p.Y >= keysTop {
						if activeFinger < 0 && toolbarFinger < 0 {
							keyboard.touch(p, time.Now())
						}
						continue
					}
					if keyboard.hold.id >= 0 {
						continue
					}
				}

				{
					if p.Phase == "down" && p.Y < toolbarHeight {
						if toolbarFinger < 0 && activeFinger < 0 {
							toolbarFinger = p.ID
							toolbarTap = toolbarHit(p.X)
						}
						continue
					}
					if p.ID == toolbarFinger {
						if p.Phase == "move" && (p.Y >= toolbarHeight || toolbarHit(p.X) != toolbarTap) {
							toolbarTap = 0
						}
						if p.Phase == "up" || p.Phase == "cancel" {
							if p.Phase == "up" && p.Y < toolbarHeight && toolbarHit(p.X) == toolbarTap {
								switch toolbarTap {
								case 1:
									manualFit = fitQR
									fitSeen = false
									pairStable = 0
									setPairView(!fitQR)
								case 2:
									toggleKeyboard()
								}
							}
							toolbarFinger = -1
						}
						continue
					}
					if toolbarFinger >= 0 {
						continue
					}
					if p.Y < toolbarHeight {
						if p.ID == activeFinger && p.Phase == "up" {
							activeFinger = -1
						}
						continue
					}
				}

				switch p.Phase {
				case "down":
					if activeFinger < 0 {
						if keyboard != nil {
							keyboard.resetTyping()
						}
						activeFinger = p.ID
						prevX, prevY, startY = p.X, p.Y, p.Y
						scroll = false
						inject(xproto.MotionNotify, 0, p.X, p.Y)
					}
				case "move":
					if activeFinger != p.ID {
						continue
					}
					if !scroll && (p.Y-startY > 18 || startY-p.Y > 18) {
						scroll = true
					}
					if scroll && abs(p.Y-prevY) >= 26 {
						d := byte(5)
						if p.Y > prevY {
							d = 4
						}
						inject(xproto.ButtonPress, d, p.X, p.Y)
						inject(xproto.ButtonRelease, d, p.X, p.Y)
						prevX, prevY = p.X, p.Y
					}
				case "up":
					if activeFinger == p.ID && !scroll && abs(p.X-prevX) < 25 && (keyboard == nil || p.Y < keysTop) {
						inject(xproto.MotionNotify, 0, p.X, p.Y)
						if keyboard == nil || p.Y < keysTop {
							lastAppTouch = time.Now()
						}
						inject(xproto.ButtonPress, 1, p.X, p.Y)
						inject(xproto.ButtonRelease, 1, p.X, p.Y)
					}
					if activeFinger == p.ID {
						activeFinger = -1
					}
				case "cancel":
					if activeFinger == p.ID {
						activeFinger = -1
					}
				}
			}
		}
	}
}
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

type paintPanel struct {
	c    *xgb.Conn
	win  xproto.Window
	gc   xproto.Gcontext
	font xproto.Font
}

func newPaintPanel(c *xgb.Conn, win xproto.Window) (*paintPanel, error) {
	f, e := xproto.NewFontId(c)
	if e != nil {
		return nil, e
	}
	if e = xproto.OpenFontChecked(c, f, 5, "10x20").Check(); e != nil {
		if e = xproto.OpenFontChecked(c, f, 5, "fixed").Check(); e != nil {
			return nil, e
		}
	}
	g, e := xproto.NewGcontextId(c)
	if e != nil {
		return nil, e
	}
	if e = xproto.CreateGCChecked(c, g, xproto.Drawable(win), xproto.GcForeground|xproto.GcBackground|xproto.GcFont, []uint32{0xffffff, 0x122c32, uint32(f)}).Check(); e != nil {
		return nil, e
	}
	return &paintPanel{c: c, win: win, gc: g, font: f}, nil
}
func (p *paintPanel) rect(x, y, w, h int, color uint32) {
	xproto.ChangeGC(p.c, p.gc, xproto.GcForeground, []uint32{color})
	xproto.PolyFillRectangle(p.c, xproto.Drawable(p.win), p.gc, []xproto.Rectangle{{X: int16(x), Y: int16(y), Width: uint16(w), Height: uint16(h)}})
}
func (p *paintPanel) label(x, y int, text string, c uint32) {
	xproto.ChangeGC(p.c, p.gc, xproto.GcForeground|xproto.GcBackground, []uint32{0xffffff, c})
	xproto.ImageText8(p.c, byte(len(text)), xproto.Drawable(p.win), p.gc, int16(x), int16(y), text)
}
func (p *paintPanel) free() { xproto.FreeGC(p.c, p.gc); xproto.CloseFont(p.c, p.font) }
