package main

import (
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

const toolbarHeight = 38
const toolbarButtonX = 778
const pairButtonX = 618

func toolbarHit(x int) int {
	if x >= toolbarButtonX && x < width-5 {
		return 2
	}
	if x >= pairButtonX && x < toolbarButtonX-5 {
		return 1
	}
	return 0
}

func newToolbar(c *xgb.Conn, parent xproto.Window) (*paintPanel, error) {
	win, err := xproto.NewWindowId(c)
	if err != nil {
		return nil, err
	}
	if err := xproto.CreateWindowChecked(c, 0, win, parent, 0, 0, width, toolbarHeight, 0, xproto.WindowClassInputOutput, 0, xproto.CwBackPixel, []uint32{0x122c32}).Check(); err != nil {
		return nil, err
	}
	p, err := newPaintPanel(c, win)
	if err != nil {
		xproto.DestroyWindow(c, win)
		return nil, err
	}
	return p, nil
}

func (p *paintPanel) paintToolbar(active, fitQR bool) {
	xproto.ConfigureWindow(p.c, p.win, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
	p.rect(0, 0, width, toolbarHeight, 0x122c32)
	p.label(18, 26, "ZapFast", 0x122c32)
	p.rect(pairButtonX, 2, toolbarButtonX-pairButtonX-5, 34, 0x225364)
	if fitQR {
		p.label(pairButtonX+22, 26, "Normal view", 0x225364)
	} else {
		p.label(pairButtonX+47, 26, "Fit QR", 0x225364)
	}
	p.rect(toolbarButtonX, 2, width-toolbarButtonX-5, 34, 0x225364)
	if active {
		p.label(toolbarButtonX+17, 26, "Hide keyboard", 0x225364)
	} else {
		p.label(toolbarButtonX+47, 26, "Keyboard", 0x225364)
	}
}
