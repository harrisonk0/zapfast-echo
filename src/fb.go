package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

type fbVar struct {
	W, H, VW, VH, X, Y, BPP, Gray uint32
	Red, Green, Blue, Alpha       [3]uint32
	_                             [20]uint32
}
type fbFix struct {
	_                       [16]byte
	Start                   uint
	Size, Type, Aux, Visual uint32
	PanX, PanY, Wrap, _     uint16
	Stride                  uint32
	MMIO                    uint
	MMIOLen, Accel          uint32
	Cap                     uint16
	_                       [3]uint16
}
type framebuf struct {
	f               *os.File
	mem             []byte
	v               fbVar
	pitch, rotation int
	scratch         []byte
}

func ioctl(f *os.File, op uintptr, p unsafe.Pointer) error {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), op, uintptr(p))
	if e != 0 {
		return e
	}
	return nil
}
func panelTarget(l lease) (target, error) {
	if l.Kind != "fbdev" || l.Device != "/dev/fb0" && l.Device != "/dev/graphics/fb0" {
		return nil, errors.New("this pilot needs a stock fbdev panel lease")
	}
	if l.Rotation != 0 && l.Rotation != 90 {
		return nil, errors.New("unexpected panel rotation")
	}
	f, e := os.OpenFile(l.Device, os.O_RDWR, 0)
	if e != nil {
		return nil, e
	}
	var v fbVar
	var fx fbFix
	if e = ioctl(f, 0x4600, unsafe.Pointer(&v)); e == nil {
		e = ioctl(f, 0x4602, unsafe.Pointer(&fx))
	}
	if e != nil {
		f.Close()
		return nil, e
	}
	w, h := width, height
	if l.Rotation == 90 {
		w, h = h, w
	}
	if int(v.W) != w || int(v.H) != h || v.BPP != 32 || fx.Stride < 4*(v.W+v.X) || v.X > 4096 || v.Y > 4096 || fx.Stride > 32768 || v.Red[1] != 8 || v.Green[1] != 8 || v.Blue[1] != 8 || v.Red[0] > 24 || v.Green[0] > 24 || v.Blue[0] > 24 || v.Red[2]|v.Green[2]|v.Blue[2] != 0 {
		f.Close()
		return nil, fmt.Errorf("unsupported framebuffer layout %dx%d, %d bpp, stride %d, rotation %d", v.W, v.H, v.BPP, fx.Stride, l.Rotation)
	}
	n := int(fx.Stride) * (h + int(v.Y))
	if fx.Size != 0 && uint32(n) > fx.Size {
		f.Close()
		return nil, errors.New("framebuffer map would exceed its advertised size")
	}
	mem, e := syscall.Mmap(int(f.Fd()), 0, n, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if e != nil {
		f.Close()
		return nil, e
	}
	_ = ioctl(f, 0x4611, nil)
	return &framebuf{f: f, mem: mem, v: v, pitch: int(fx.Stride), rotation: l.Rotation, scratch: make([]byte, w*h*4)}, nil
}
func (b *framebuf) close() { syscall.Munmap(b.mem); b.f.Close() }
func (b *framebuf) render(src []byte) error {
	w, h := int(b.v.W), int(b.v.H)
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			sx, sy := dx, dy
			if b.rotation == 90 {
				sx, sy = dy, w-1-dx
			}
			s := (sy*width + sx) * 4
			d := (dy*w + dx) * 4
			v := uint32(src[s])<<b.v.Blue[0] | uint32(src[s+1])<<b.v.Green[0] | uint32(src[s+2])<<b.v.Red[0]
			if b.v.Alpha[1] == 8 && b.v.Alpha[0] <= 24 {
				v |= 0xff << b.v.Alpha[0]
			}
			binary.LittleEndian.PutUint32(b.scratch[d:], v)
		}
		o := (dy+int(b.v.Y))*b.pitch + int(b.v.X)*4
		copy(b.mem[o:o+w*4], b.scratch[dy*w*4:(dy+1)*w*4])
	}
	return nil
}
