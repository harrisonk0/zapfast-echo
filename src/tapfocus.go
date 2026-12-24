package main

import (
	"context"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	atspiRolePasswordText uint32 = 40
	atspiRoleText         uint32 = 61
	atspiRoleEntry        uint32 = 79
	atspiTextInterface           = "org.a11y.atspi.Text"
)

// Prediction requires a fresh, allow-listed cleartext role and scoped cursor
// metadata. No text methods (including GetText and GetCharacterAtOffset) or
// text change signals are called. In particular we don't read even the length
// or caret of a protected or unclassified field. No assumption based on name.
func (f *focusService) tapCursor(ctx context.Context, event focusEvent) tapCursor {
	if f == nil || !event.gained || !event.editable || event.sender == "" || event.path == "" {
		return tapCursor{}
	}
	q, cancel := context.WithTimeout(ctx, 135*time.Millisecond)
	defer cancel()
	return readTapCursor(q, f.conn.Object(event.sender, event.path), event.node)
}
func readTapCursor(ctx context.Context, obj dbus.BusObject, node string) tapCursor {
	var role uint32
	if obj.CallWithContext(ctx, "org.a11y.atspi.Accessible.GetRole", 0).Store(&role) != nil || !tapClearRole(role) {
		return tapCursor{}
	}
	var state []uint32
	if obj.CallWithContext(ctx, "org.a11y.atspi.Accessible.GetState", 0).Store(&state) != nil || !hasATSPIState(state, atspiFocused) || !hasATSPIState(state, atspiEditable) {
		return tapCursor{}
	}
	var selected int32
	if obj.CallWithContext(ctx, atspiTextInterface+".GetNSelections", 0).Store(&selected) != nil || selected != 0 {
		return tapCursor{}
	}
	prop := func(name string) (int32, bool) {
		var v dbus.Variant
		if obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, atspiTextInterface, name).Store(&v) != nil {
			return -1, false
		}
		n, ok := v.Value().(int32)
		return n, ok && n >= 0
	}
	at, ok := prop("CaretOffset")
	if !ok {
		return tapCursor{}
	}
	n, ok := prop("CharacterCount")
	if !ok || at > n {
		return tapCursor{}
	}
	return tapCursor{node: node, at: int(at), count: int(n), clear: true}
}
func tapClearRole(role uint32) bool { return role == atspiRoleText || role == atspiRoleEntry }
