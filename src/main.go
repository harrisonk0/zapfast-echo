package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const id = "zapfast-echo"
const version = "0.22.2-6"
const bundle = "runtime.tar.gz"

type args = map[string]any
type packet struct {
	ID     uint32
	OK     bool
	Result json.RawMessage
	Event  string
	Data   json.RawMessage
	Error  struct{ Code, Message string }
}
type api struct {
	conn net.Conn
	rd   *bufio.Reader
	rx   chan packet
	done chan struct{}
	seq  uint32
}
type lease struct {
	Kind, Device            string
	Width, Height, Rotation int
}
type contact struct {
	ID, X, Y int
	Phase    string
}

func dial(path string) (*api, error) {
	c, e := net.DialTimeout("unix", path, 3*time.Second)
	if e != nil {
		return nil, e
	}
	a := &api{conn: c, rd: bufio.NewReader(c), rx: make(chan packet, 96), done: make(chan struct{})}
	go func() {
		defer close(a.rx)
		for {
			var n uint32
			if binary.Read(a.rd, binary.BigEndian, &n) != nil || n == 0 || n > 65536 {
				return
			}
			b := make([]byte, n)
			if _, e := io.ReadFull(a.rd, b); e != nil {
				return
			}
			var p packet
			if json.Unmarshal(b, &p) != nil {
				return
			}
			select {
			case a.rx <- p:
			case <-a.done:
				return
			}
		}
	}()
	return a, nil
}
func (a *api) close() { close(a.done); a.conn.Close() }
func (a *api) request(ctx context.Context, op string, v args, out any) error {
	a.seq++
	b, e := json.Marshal(args{"id": a.seq, "op": op, "args": v})
	if e != nil {
		return e
	}
	var f bytes.Buffer
	binary.Write(&f, binary.BigEndian, uint32(len(b)))
	f.Write(b)
	a.conn.SetWriteDeadline(time.Now().Add(time.Second))
	if _, e = a.conn.Write(f.Bytes()); e != nil {
		return e
	}
	t := time.NewTimer(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case p, ok := <-a.rx:
			if !ok {
				return io.EOF
			}
			if p.ID != a.seq {
				continue
			}
			if !p.OK {
				return fmt.Errorf("%s: %s (%s)", op, p.Error.Code, p.Error.Message)
			}
			if out != nil {
				return json.Unmarshal(p.Result, out)
			}
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			return fmt.Errorf("%s timed out", op)
		}
	}
}
func (a *api) page(ctx context.Context, message string) error {
	return a.request(ctx, "scene.set", args{"on": "page", "scene": args{"type": "column", "children": []args{{"type": "text", "text": message}, {"type": "button", "label": "Open ZapFast", "id": "launch"}}}}, nil)
}

func main() {
	log.SetFlags(0)
	if (filepath.Base(os.Args[0]) == "xkbcomp" || filepath.Base(os.Args[0]) == "fc-match") && len(os.Args) > 1 {
		root := os.Getenv("ZAP_SIDE_ROOT")
		if root == "" {
			os.Exit(2)
		}
		c := armCommand(root, "usr/bin/"+filepath.Base(os.Args[0]), os.Args[1:]...)
		c.Env = os.Environ()
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		if c.Run() != nil {
			os.Exit(1)
		}
		return
	}
	if e := run(); e != nil {
		log.Print(e)
		os.Exit(1)
	}
}
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer umaskRestore(syscall.Umask(0077))
	state, bin, sock := os.Getenv("TECHO5_ADDON_STATE"), os.Getenv("TECHO5_ADDON_BIN"), os.Getenv("TECHO5_ADDON_API")
	if !filepath.IsAbs(state) || !filepath.IsAbs(bin) || !filepath.IsAbs(sock) {
		return errors.New("TECHO5 add-on environment is missing")
	}
	root, e := installRuntime(state, bin)
	if e != nil {
		return e
	}
	if _, err := extractBundle(state, "focus-0.22.2-3", filepath.Join(bin, "focus.tar.gz"), false); err != nil {
		log.Printf("AT-SPI support unavailable; use the Keyboard button: %v", err)
	}
	if _, err := extractBundle(state, keyboardCache, filepath.Join(bin, keyboardAsset), false); err != nil {
		log.Printf("Echo Tap British dictionary unavailable; using plain touch typing: %v", err)
	}
	for ctx.Err() == nil {
		if e = serve(ctx, root, state, sock); e != nil && ctx.Err() == nil {
			log.Print(e)
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
	return nil
}
func umaskRestore(mode int) { syscall.Umask(mode) }
func serve(ctx context.Context, root, state, sock string) error {
	a, e := dial(sock)
	if e != nil {
		return e
	}
	defer a.close()
	var hello struct {
		Device struct {
			Board         string
			Width, Height int
		}
	}
	if e = a.request(ctx, "hello", args{"api": 1}, &hello); e != nil {
		return e
	}
	if hello.Device.Board != "cronos" || hello.Device.Width != 960 || hello.Device.Height != 480 {
		return errors.New("this build only supports the 960x480 Cronos Echo Show 5")
	}
	if e = a.page(ctx, "ZapFast for Echo Show 5. Tap Open ZapFast. Tap Keyboard at the top right for the typing keyboard. Swipe down from the top edge to return to TECHO5."); e != nil {
		return e
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case p, ok := <-a.rx:
			if !ok {
				return io.EOF
			}
			if p.Event != "touch" {
				continue
			}
			var tap struct{ ID, On string }
			if json.Unmarshal(p.Data, &tap) != nil || tap.ID != "launch" || tap.On != "page" {
				continue
			}
			var l lease
			if e = a.request(ctx, "panel.take", args{}, &l); e != nil {
				log.Print(e)
				continue
			}
			e = screen(ctx, a, root, state, l)
			rctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			rel := a.request(rctx, "panel.release", args{}, nil)
			cancel()
			if e != nil {
				log.Printf("panel session: %v", e)
				_ = a.page(ctx, "ZapFast stopped. The clock has its screen back. Check the add-on log before retrying.")
			}
			if errors.Is(rel, io.EOF) {
				return rel
			}
		}
	}
}
func writeAuth(file string) error {
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, uint16(65535))
	cookie := make([]byte, 16)
	if _, e := rand.Read(cookie); e != nil {
		return e
	}
	for _, v := range [][]byte{nil, nil, []byte("MIT-MAGIC-COOKIE-1"), cookie} {
		binary.Write(&b, binary.BigEndian, uint16(len(v)))
		b.Write(v)
	}
	return os.WriteFile(file, b.Bytes(), 0600)
}
func armCommand(root, app string, argv ...string) *exec.Cmd {
	lib := filepath.Join(root, "usr/lib/aarch64-linux-gnu")
	loader := filepath.Join(lib, "ld-linux-aarch64.so.1")
	if !filepath.IsAbs(app) {
		app = filepath.Join(root, app)
	}
	params := append([]string{"--library-path", lib, "--preload", filepath.Join(lib, "libnss_wrapper.so"), app}, argv...)
	return exec.Command(loader, params...)
}
func newScratch() (string, error) { return os.MkdirTemp("/tmp", "zfe-") }

// The dedicated TECHO5 tmpfs is noexec, so only caches go there. XKB helper
// invocations, sockets, and other per-panel objects keep their existing path.
func cacheDir(parent string) (string, error) {
	if !safePath(parent) {
		return "", errors.New("missing or unsafe TECHO5_ADDON_TMP path")
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(parent, &st); err != nil {
		return "", fmt.Errorf("inspect add-on cache filesystem: %w", err)
	}
	if st.Type != 0x01021994 { // Linux TMPFS_MAGIC
		return "", errors.New("add-on cache directory is not tmpfs")
	}
	cache := filepath.Join(parent, "cache")
	if err := privateDir(cache); err != nil {
		return "", err
	}
	return cache, nil
}
func child(c *exec.Cmd, env []string, dir string) (<-chan error, error) {
	c.Dir = dir
	c.Env = env
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if c.Stdout == nil {
		c.Stdout = os.Stderr
	}
	if c.Stderr == nil {
		c.Stderr = os.Stderr
	}
	if e := c.Start(); e != nil {
		return nil, e
	}
	ch := make(chan error, 1)
	go func() { ch <- c.Wait(); close(ch) }()
	return ch, nil
}
func stopChild(c *exec.Cmd, ch <-chan error) {
	if c.Process == nil {
		return
	}
	_ = syscall.Kill(-c.Process.Pid, syscall.SIGTERM)
	select {
	case <-ch:
	case <-time.After(time.Second):
		_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
		<-ch
	}
}
func envPairs(root, state, tmp, cache, display, auth string) []string {
	lib := filepath.Join(root, "usr/lib/aarch64-linux-gnu")
	return []string{"PATH=" + filepath.Join(tmp, "helper") + ":/usr/bin:/bin", "LANG=C.UTF-8", "NSS_WRAPPER_PASSWD=" + filepath.Join(tmp, "passwd"), "NSS_WRAPPER_GROUP=" + filepath.Join(tmp, "group"), "HOME=" + filepath.Join(state, "home"), "XDG_RUNTIME_DIR=" + tmp, "TMPDIR=" + tmp, "XDG_CONFIG_HOME=" + filepath.Join(state, "config"), "XDG_DATA_HOME=" + filepath.Join(state, "data"), "XDG_CACHE_HOME=" + cache, "MESA_SHADER_CACHE_DIR=" + cache, "MESA_SHADER_CACHE_MAX_SIZE=8M", "XDG_SESSION_TYPE=x11", "DISPLAY=" + display, "XAUTHORITY=" + auth, "DBUS_SESSION_BUS_ADDRESS=unix:path=" + filepath.Join(tmp, "bus"), "ZAP_SIDE_ROOT=" + root, "GALLIUM_DRIVER=llvmpipe", "LP_NUM_THREADS=2", "LIBGL_ALWAYS_SOFTWARE=1", "LIBGL_DRIVERS_PATH=" + filepath.Join(lib, "dri"), "__EGL_VENDOR_LIBRARY_FILENAMES=" + filepath.Join(root, "usr/share/glvnd/egl_vendor.d/50_mesa.json"), "WINIT_UNIX_BACKEND=x11", "WINIT_X11_SCALE_FACTOR=1", "XKB_CONFIG_ROOT=" + filepath.Join(root, "usr/share/X11/xkb"), "FONTCONFIG_FILE=" + filepath.Join(tmp, "fonts.conf"), "SSL_CERT_FILE=" + filepath.Join(root, "ssl/certs.pem"), "RUST_LOG=warn"}
}
func safePath(p string) bool { return filepath.IsAbs(p) && !strings.ContainsAny(p, "\n\r\t:<'\"& ") }
