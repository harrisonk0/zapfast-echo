package main

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const keysTop = 224
const tapH = height - keysTop
const tapWidth = width
const repeatInitial = 440 * time.Millisecond
const repeatInterval = 82 * time.Millisecond

var tapBG = color.RGBA{18, 26, 32, 255}
var tapKey = color.RGBA{40, 55, 65, 255}
var tapAlt = color.RGBA{54, 72, 84, 255}
var tapGreen = color.RGBA{27, 139, 120, 255}
var tapInk = color.RGBA{242, 249, 248, 255}
var tapDim = color.RGBA{157, 178, 186, 255}

type tapButton struct {
	r         image.Rectangle
	id, label string
	shade     color.RGBA
}

type tapHold struct {
	id     int
	button string
	next   time.Time
}

func (h *tapHold) cancel() { h.id = -1; h.button = ""; h.next = time.Time{} }
func (h *tapHold) press(id int, button string, now time.Time) {
	h.id = id
	h.button = button
	h.next = time.Time{}
	if button == "bk" {
		h.next = now.Add(repeatInitial)
	}
}
func (h *tapHold) due(now time.Time) bool {
	if h.id < 0 || h.button != "bk" || h.next.IsZero() || now.Before(h.next) {
		return false
	}
	// Skip missed ticks instead of replaying a burst after a pause.
	h.next = now.Add(repeatInterval)
	return true
}

type echoTap struct {
	c                 *xgb.Conn
	root, win, target xproto.Window
	gc                xproto.Gcontext
	orig              *xproto.GetGeometryReply
	pic               *image.RGBA
	face, bold, small font.Face
	mapping           *xproto.GetKeyboardMappingReply
	first             xproto.Keycode
	model             tapModel
	readCursor        func() tapCursor
	buttons           []tapButton
	hold              tapHold
	shifted, numbers  bool
}

func startEchoTap(c *xgb.Conn, root, target xproto.Window, lex *tapLexicon, readCursor func() tapCursor) (*echoTap, error) {
	k := &echoTap{c: c, root: root, target: target, model: tapModel{lex: lex}, readCursor: readCursor, pic: image.NewRGBA(image.Rect(0, 0, tapWidth, tapH))}
	k.hold.cancel()
	success := false
	defer func() {
		if !success {
			k.close()
		}
	}()
	setup := xproto.Setup(c)
	k.first = setup.MinKeycode
	m, err := xproto.GetKeyboardMapping(c, k.first, byte(setup.MaxKeycode-k.first)+1).Reply()
	if err != nil {
		return nil, err
	}
	k.mapping = m
	geom, err := xproto.GetGeometry(c, xproto.Drawable(target)).Reply()
	if err != nil {
		return nil, err
	}
	available := keysTop - int(geom.Y)
	if available < 128 {
		return nil, errors.New("invalid ZapFast geometry for Echo Tap")
	}
	win, err := xproto.NewWindowId(c)
	if err != nil {
		return nil, err
	}
	if err = xproto.CreateWindowChecked(c, 24, win, root, 0, keysTop, tapWidth, tapH, 0, xproto.WindowClassInputOutput, 0, xproto.CwBackPixel|xproto.CwOverrideRedirect, []uint32{0, 1}).Check(); err != nil {
		return nil, err
	}
	k.win = win
	gc, err := xproto.NewGcontextId(c)
	if err != nil {
		return nil, err
	}
	if err = xproto.CreateGCChecked(c, gc, xproto.Drawable(win), 0, nil).Check(); err != nil {
		return nil, err
	}
	k.gc = gc
	if k.face, err = tapFont(goregular.TTF, 22); err != nil {
		return nil, err
	}
	if k.bold, err = tapFont(gomedium.TTF, 20); err != nil {
		return nil, err
	}
	if k.small, err = tapFont(goregular.TTF, 16); err != nil {
		return nil, err
	}
	name := "Echo Tap Keyboard"
	xproto.ChangeProperty(c, xproto.PropModeReplace, win, xproto.AtomWmName, xproto.AtomString, 8, uint32(len(name)), []byte(name))
	if err = xproto.ConfigureWindowChecked(c, target, xproto.ConfigWindowHeight, []uint32{uint32(available)}).Check(); err != nil {
		return nil, err
	}
	k.orig = geom
	if err = xproto.MapWindowChecked(c, win).Check(); err != nil {
		return nil, err
	}
	xproto.ConfigureWindow(c, win, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
	if err = xproto.SetInputFocusChecked(c, xproto.InputFocusPointerRoot, target, 0).Check(); err != nil {
		return nil, err
	}
	k.draw()
	success = true
	return k, nil
}
func (k *echoTap) close() {
	k.hold.cancel()
	k.model.reset()
	if k.win != 0 {
		xproto.DestroyWindow(k.c, k.win)
		k.win = 0
	}
	if k.gc != 0 {
		xproto.FreeGC(k.c, k.gc)
		k.gc = 0
	}
	if k.face != nil {
		k.face.Close()
	}
	if k.bold != nil {
		k.bold.Close()
	}
	if k.small != nil {
		k.small.Close()
	}
	if k.orig != nil {
		xproto.ConfigureWindow(k.c, k.target, xproto.ConfigWindowHeight, []uint32{uint32(k.orig.Height)})
		xproto.ClearArea(k.c, true, k.target, 0, 0, 0, 0)
		k.orig = nil
	}
}
func tapFont(data []byte, size float64) (font.Face, error) {
	f, e := opentype.Parse(data)
	if e != nil {
		return nil, e
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}
func tapRect(im *image.RGBA, r image.Rectangle, c color.RGBA) {
	const rad = 8
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			dx := max(0, max(r.Min.X+rad-x, x-(r.Max.X-rad-1)))
			dy := max(0, max(r.Min.Y+rad-y, y-(r.Max.Y-rad-1)))
			if dx*dx+dy*dy <= rad*rad {
				im.SetRGBA(x, y, c)
			}
		}
	}
}
func tapLabel(im *image.RGBA, s string, f font.Face, x, y int, c color.RGBA) {
	d := font.Drawer{Dst: im, Src: image.NewUniform(c), Face: f}
	d.Dot = fixed.P(x-d.MeasureString(s).Round()/2, y)
	d.DrawString(s)
}
func (k *echoTap) layout() {
	k.buttons = k.buttons[:0]
	add := func(id, label string, x, y, w, h int, c color.RGBA) {
		k.buttons = append(k.buttons, tapButton{image.Rect(x, y, x+w, y+h), id, label, c})
	}
	choices := k.model.choices()
	for i, s := range choices {
		shade := tapKey
		if s.correction {
			shade = tapGreen
		}
		add("word:"+s.text, s.text, 12+i*312, 7, 304, 44, shade)
		if s.correction {
			add("keep", "Keep spelling", 636, 7, 304, 44, tapAlt)
		}
	}
	// Keep spelling must remain above the rightmost suggestion when a correction is shown.
	if len(choices) > 0 && choices[0].correction && len(choices) > 2 {
		k.buttons = k.buttons[:3]
	}
	rows := []string{"qwertyuiop", "asdfghjkl", "zxcvbnm"}
	if k.numbers {
		rows = []string{"1234567890", "@#$%&*()-", `!?"'/:;`}
	}
	for j, row := range rows {
		x := 12
		if j == 1 {
			x = 58
		}
		if j == 2 {
			x = 107
		}
		for _, s := range row {
			label := string(s)
			if k.shifted {
				label = strings.ToUpper(label)
			}
			add(label, label, x, 59+j*49, 88, 44, tapKey)
			x += 94
		}
	}
	add("shift", "Shift", 12, 157, 88, 44, tapAlt)
	add("bk", "Backspace", 765, 157, 183, 44, tapAlt)
	mode := "123"
	if k.numbers {
		mode = "ABC"
	}
	add("mode", mode, 12, 206, 88, 44, tapAlt)
	if k.numbers {
		add("left", "Left", 106, 206, 88, 44, tapAlt)
		add("right", "Right", 766, 206, 88, 44, tapAlt)
	} else {
		add(",", ",", 106, 206, 88, 44, tapKey)
		add(".", ".", 766, 206, 88, 44, tapKey)
	}
	add("space", "space", 200, 206, 560, 44, tapKey)
	add("enter", "Enter", 860, 206, 88, 44, tapAlt)
}
func (k *echoTap) draw() {
	k.layout()
	im := k.pic
	draw.Draw(im, im.Bounds(), image.NewUniform(tapBG), image.Point{}, draw.Src)
	if len(k.model.choices()) == 0 && k.model.boundary && k.model.lex != nil {
		tapLabel(im, "Suggestions appear as you type", k.small, tapWidth/2, 34, tapDim)
	}
	for _, b := range k.buttons {
		shade := b.shade
		if (b.id == k.hold.button || (b.id == "shift" && k.shifted)) && shade != tapGreen {
			shade = color.RGBA{63, 87, 99, 255}
		}
		tapRect(im, b.r, shade)
		face := k.face
		if len(b.label) > 1 {
			face = k.bold
		}
		if strings.HasPrefix(b.id, "word:") && len(b.label) > 21 {
			face = k.small
		}
		tapLabel(im, b.label, face, (b.r.Min.X+b.r.Max.X)/2, b.r.Min.Y+30, tapInk)
	}
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i], im.Pix[i+2] = im.Pix[i+2], im.Pix[i]
	}
	for y := 0; y < tapH; y += 24 {
		n := min(24, tapH-y)
		xproto.PutImage(k.c, xproto.ImageFormatZPixmap, xproto.Drawable(k.win), k.gc, tapWidth, uint16(n), 0, int16(y), 0, 24, im.Pix[y*im.Stride:(y+n)*im.Stride])
	}
	k.c.Sync()
}
func (k *echoTap) hit(x, y int) string {
	for _, b := range k.buttons {
		if image.Pt(x, y-keysTop).In(b.r) {
			return b.id
		}
	}
	return ""
}
func (k *echoTap) resetTyping() { k.model.reset(); k.hold.cancel(); k.draw() }
func (k *echoTap) touch(p contact, now time.Time) {
	at := k.hit(p.X, p.Y)
	switch p.Phase {
	case "down":
		if k.hold.id < 0 {
			k.hold.press(p.ID, at, now)
			if at == "bk" {
				k.typeKey(at)
			}
			k.draw()
		}
	case "move":
		if p.ID == k.hold.id && at != k.hold.button {
			k.hold.button = ""
			k.hold.next = time.Time{}
			k.draw()
		}
	case "up", "cancel":
		if p.ID != k.hold.id {
			return
		}
		button := k.hold.button
		k.hold.cancel()
		if p.Phase == "up" && at == button && button != "" && button != "bk" {
			k.typeKey(button)
		}
		k.draw()
	}
}
func (k *echoTap) tick(now time.Time) {
	if k.hold.due(now) {
		k.typeKey("bk")
		k.draw()
	}
}
func (k *echoTap) typeKey(id string) {
	switch id {
	case "shift":
		k.shifted = !k.shifted
		return
	case "mode":
		k.numbers = !k.numbers
		k.shifted = false
		return
	}
	if !k.hasFocus() {
		k.model.reset()
		k.hold.cancel()
		return
	}
	meta := tapCursor{}
	if k.readCursor != nil && k.model.lex != nil {
		meta = k.readCursor()
	}
	k.model.key(id, meta, k.send)
	k.shifted = false
}
func (k *echoTap) hasFocus() bool {
	f, e := xproto.GetInputFocus(k.c).Reply()
	if e != nil || f == nil {
		return false
	}
	w := f.Focus
	for j := 0; j < 8 && w != 0 && w != 1 && w != k.root; j++ {
		if w == k.target {
			return true
		}
		p, e := xproto.QueryTree(k.c, w).Reply()
		if e != nil || p == nil || p.Parent == w {
			break
		}
		w = p.Parent
	}
	return false
}
func (k *echoTap) keycode(sym xproto.Keysym) (xproto.Keycode, bool) {
	if k.mapping == nil || k.mapping.KeysymsPerKeycode < 2 {
		return 0, false
	}
	n := int(k.mapping.KeysymsPerKeycode)
	for i, v := range k.mapping.Keysyms {
		if v == sym && i%n <= 1 {
			return k.first + xproto.Keycode(i/n), i%n == 1
		}
	}
	return 0, false
}
func (k *echoTap) send(id string) bool {
	sym := map[string]xproto.Keysym{"bk": 0xff08, "enter": 0xff0d, "space": 0x20, "left": 0xff51, "right": 0xff53}[id]
	if sym == 0 {
		r, size := utf8.DecodeRuneInString(id)
		if len(id) != size || r > 127 {
			return false
		}
		sym = xproto.Keysym(r)
	}
	code, shifted := k.keycode(sym)
	shift, _ := k.keycode(0xffe1)
	if code == 0 || (shifted && shift == 0) {
		return false
	}
	inject := func(kind byte, kc xproto.Keycode) { xtest.FakeInput(k.c, kind, byte(kc), 0, k.root, 0, 0, 0) }
	if shifted {
		inject(xproto.KeyPress, shift)
	}
	inject(xproto.KeyPress, code)
	inject(xproto.KeyRelease, code)
	if shifted {
		inject(xproto.KeyRelease, shift)
	}
	return true
}
