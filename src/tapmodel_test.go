package main

import (
	"strings"
	"testing"
	"time"
)

func testTapLex(t *testing.T) *tapLexicon {
	t.Helper()
	l, e := parseTapLexicon(strings.NewReader("1colour\n1colours\n1echo\n1favourite\n1hello\n1the\n1their\n1theirs\n1then\n1there\n"))
	if e != nil {
		t.Fatal(e)
	}
	return l
}

type testEdit struct {
	model tapModel
	value string
	at    int
	node  string
	clear bool
}

func (x *testEdit) input(id string) {
	x.model.key(id, tapCursor{node: x.node, at: x.at, count: len(x.value), clear: x.clear}, func(key string) bool {
		switch key {
		case "bk":
			if x.at > 0 {
				x.value = x.value[:x.at-1] + x.value[x.at:]
				x.at--
			}
			return true
		case "space":
			key = " "
		case "left":
			if x.at > 0 {
				x.at--
			}
			return true
		case "right":
			if x.at < len(x.value) {
				x.at++
			}
			return true
		}
		x.value = x.value[:x.at] + key + x.value[x.at:]
		x.at += len(key)
		return true
	})
}
func (x *testEdit) word(s string) {
	for _, c := range s {
		x.input(string(c))
	}
}

func TestEchoTapCommonCorrectionAndUKCompletion(t *testing.T) {
	x := testEdit{clear: true, node: "message", model: tapModel{lex: testTapLex(t)}}
	x.word("teh")
	if len(x.model.choices()) == 0 || x.model.choices()[0] != (tapChoice{"the", true}) {
		t.Fatal("no correction choice")
	}
	x.input("space")
	if x.value != "the " {
		t.Fatalf("got %q", x.value)
	}
	x.word("colo")
	x.input("word:colour")
	if x.value != "the colour " {
		t.Fatalf("got %q", x.value)
	}
	x.word("Teh")
	x.input("keep")
	if x.value != "the colour Teh " {
		t.Fatalf("keep-spelling lost: %q", x.value)
	}
	x.word("HEL")
	x.input("word:HELLO")
	if x.value != "the colour Teh HELLO " {
		t.Fatalf("capitalisation lost: %q", x.value)
	}
}
func TestEchoTapMixedCursorEditAndStaleChoice(t *testing.T) {
	x := testEdit{clear: true, node: "message", model: tapModel{lex: testTapLex(t)}}
	x.word("hello")
	x.input("space")
	x.word("teh")
	x.at = 0 // caret repositioned without text change while a correction is visible
	x.input("word:the")
	if x.value != "hello teh" || len(x.model.choices()) != 0 {
		t.Fatal("stale suggestion edited existing text")
	}
	x.word("teh")
	x.input("space")
	if x.value != "teh hello teh" {
		t.Fatalf("mid-word typing moved or replaced existing text: %q", x.value)
	}
	x.at = len(x.value)
	x.input("space")
	x.word("teh")
	x.input("space")
	if x.value != "teh hello teh the " {
		t.Fatalf("suggestions failed to recover at a confirmed boundary: %q", x.value)
	}
	x.input("left")
	x.input("bk")
	if x.value != "teh hello teh th " {
		t.Fatalf("left then backspace changed wrong location: %q", x.value)
	}
}
func TestEchoTapProtectedOrUnverifiedFieldsArePlainOnly(t *testing.T) {
	x := testEdit{clear: true, node: "message", model: tapModel{lex: testTapLex(t)}}
	x.word("teh")
	x.node, x.value, x.at, x.clear = "protected", "", 0, false
	x.input("word:the")
	x.word("teh")
	x.input("space")
	if x.value != "teh " || x.model.n != 0 || len(x.model.choices()) != 0 {
		t.Fatal("protected input tracked or changed")
	}
	for i, b := range x.model.typed {
		if b != 0 {
			t.Fatalf("typed buffer byte %d not cleared", i)
		}
	}
	if tapClearRole(atspiRolePasswordText) || tapClearRole(0) || !tapClearRole(atspiRoleEntry) || !tapClearRole(atspiRoleText) {
		t.Fatal("bad cleartext-role policy")
	}
}
func TestEchoTapRepeatCadenceAndCancellation(t *testing.T) {
	base := time.Unix(100, 0)
	var h tapHold
	h.cancel()
	h.press(1, "bk", base)
	if h.due(base.Add(repeatInitial-time.Millisecond)) || !h.due(base.Add(repeatInitial)) {
		t.Fatal("incorrect initial delay")
	}
	if h.due(base.Add(repeatInitial+repeatInterval-time.Millisecond)) || !h.due(base.Add(repeatInitial+repeatInterval)) {
		t.Fatal("incorrect repeat interval")
	}
	if !h.due(base.Add(10*time.Second)) || h.due(base.Add(10*time.Second)) {
		t.Fatal("missed ticks burst or no repeat")
	}
	h.cancel()
	if h.due(base.Add(time.Hour)) {
		t.Fatal("repeat survived lift/cancel")
	}
	h.press(2, "a", base)
	if h.due(base.Add(time.Hour)) {
		t.Fatal("normal key repeats")
	}
}
