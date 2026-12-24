package main

import (
	"bytes"
	"errors"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

func findAppWindow(c *xgb.Conn, root xproto.Window) (xproto.Window, error) {
	tree, e := xproto.QueryTree(c, root).Reply()
	if e != nil {
		return 0, e
	}
	for i := len(tree.Children) - 1; i >= 0; i-- {
		w := tree.Children[i]
		a, e := xproto.GetWindowAttributes(c, w).Reply()
		if e != nil || a.MapState != xproto.MapStateViewable {
			continue
		}
		p, e := xproto.GetProperty(c, false, w, xproto.AtomWmClass, xproto.AtomString, 0, 64).Reply()
		if e == nil && (bytes.Equal(bytes.Trim(p.Value, "\x00"), []byte("zapfast")) || bytes.HasSuffix(p.Value, []byte("\x00zapfast\x00"))) {
			return w, nil
		}
	}
	return 0, errors.New("ZapFast window not available")
}
