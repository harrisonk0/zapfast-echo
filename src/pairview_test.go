package main

import (
	"image/color"
	"image/png"
	"os"
	"testing"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// Offline test surface for the release executable (which omits Rust's demo
// feature). Mirrors the stock centered fixed QR layout using a sample code.
func TestPaintPairFixture(t *testing.T) {
	args := os.Args
	if len(args) < 2 || args[len(args)-2] != "--" {
		t.Skip("fixture subprocess")
	}
	f, e := os.Open(args[len(args)-1])
	if e != nil {
		t.Fatal(e)
	}
	im, e := png.Decode(f)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	c, e := xgb.NewConn()
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	root := xproto.Setup(c).DefaultScreen(c).Root
	w, e := xproto.NewWindowId(c)
	if e != nil {
		t.Fatal(e)
	}
	if e = xproto.CreateWindowChecked(c, 0, w, root, 0, 0, 960, 480, 0, xproto.WindowClassInputOutput, 0, xproto.CwBackPixel|xproto.CwEventMask, []uint32{0x0b2021, xproto.EventMaskExposure | xproto.EventMaskStructureNotify}).Check(); e != nil {
		t.Fatal(e)
	}
	class := "zapfast\x00zapfast\x00"
	xproto.ChangeProperty(c, xproto.PropModeReplace, w, xproto.AtomWmClass, xproto.AtomString, 8, uint32(len(class)), []byte(class))
	p, e := newPaintPanel(c, w)
	if e != nil {
		t.Fatal(e)
	}
	defer p.free()
	if e = xproto.MapWindowChecked(c, w).Check(); e != nil {
		t.Fatal(e)
	}
	var rects []xproto.Rectangle
	b := im.Bounds()
	x0, y0 := (width-b.Dx())/2, 237
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); {
			if color.GrayModel.Convert(im.At(b.Min.X+x, b.Min.Y+y)).(color.Gray).Y > 127 {
				x++
				continue
			}
			start := x
			for x < b.Dx() && color.GrayModel.Convert(im.At(b.Min.X+x, b.Min.Y+y)).(color.Gray).Y <= 127 {
				x++
			}
			rects = append(rects, xproto.Rectangle{X: int16(x0 + start), Y: int16(y0 + y), Width: uint16(x - start), Height: 1})
		}
	}
	for {
		ev, err := c.WaitForEvent()
		if err != nil || ev == nil {
			t.Fatalf("fixture X11 ended: %v", err)
		}
		switch ev.(type) {
		case xproto.ConfigureNotifyEvent, xproto.ExposeEvent:
			p.rect(0, 0, 960, 620, 0x0b2021)
			p.rect(250, 12, 460, 600, 0x152829)
			p.label(446, 105, "ZapFast", 0x152829)
			p.label(389, 178, "Link this computer", 0x152829)
			p.rect(x0, y0, b.Dx(), b.Dy(), 0xffffff)
			xproto.ChangeGC(c, p.gc, xproto.GcForeground, []uint32{0})
			for i := 0; i < len(rects); i += 800 {
				xproto.PolyFillRectangle(c, xproto.Drawable(w), p.gc, rects[i:min(i+800, len(rects))])
			}
			p.label(330, y0+b.Dy()+29, "Open WhatsApp on your phone", 0x152829)
			p.label(330, y0+b.Dy()+53, "Tap Settings, then Linked devices", 0x152829)
		}
	}
}
