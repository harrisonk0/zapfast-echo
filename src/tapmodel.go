package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"sort"
	"strings"
)

const keyboardAsset = "keyboard.tar.gz"
const keyboardCache = "keyboard-0.22.2-5"
const maxTypedWord = 32

type lexWord struct {
	text string
	rank int
}
type tapLexicon struct{ words []lexWord }

func readTapLexicon(path string) (*tapLexicon, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseTapLexicon(f)
}
func parseTapLexicon(r io.Reader) (*tapLexicon, error) {
	l := &tapLexicon{}
	s := bufio.NewScanner(io.LimitReader(r, 2<<20))
	s.Buffer(make([]byte, 64), 256)
	last := ""
	for s.Scan() {
		ln := s.Text()
		if len(ln) < 3 || len(ln) > 40 || (ln[0] != '1' && ln[0] != '2') || !validTapWord(ln[1:]) || last >= ln[1:] || len(l.words) >= 120000 {
			return nil, errors.New("invalid Echo Tap dictionary")
		}
		last = ln[1:]
		l.words = append(l.words, lexWord{last, int(ln[0] - '0')})
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	if len(l.words) == 0 {
		return nil, errors.New("empty Echo Tap dictionary")
	}
	return l, nil
}
func validTapWord(s string) bool {
	if len(s) == 0 {
		return false
	}
	apos := false
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '\'' && !apos && i > 0 && i < len(s)-1 {
			apos = true
			continue
		}
		if b < 'a' || b > 'z' {
			return false
		}
	}
	return true
}
func (l *tapLexicon) has(s string) bool {
	if l == nil {
		return false
	}
	i := sort.Search(len(l.words), func(i int) bool { return l.words[i].text >= s })
	return i < len(l.words) && l.words[i].text == s
}

// Corrections are limited to common, unambiguous misspellings. Do not silently
// change deliberate spellings, regional variants, names, slang, or new words.
var tapTypos = map[string]string{
	"adn": "and", "agian": "again", "alot": "a lot", "becuase": "because", "beacuse": "because", "belive": "believe", "definately": "definitely", "doesnt": "doesn't", "dont": "don't", "ecjho": "echo", "freind": "friend", "haveing": "having", "havent": "haven't", "hellp": "hello", "helo": "hello", "hte": "the", "htat": "that", "liek": "like", "mesage": "message", "neccessary": "necessary", "occured": "occurred", "recieve": "receive", "recieved": "received", "seperate": "separate", "shoudl": "should", "teh": "the", "thier": "their", "thsi": "this", "tihs": "this", "tkae": "take", "tongiht": "tonight", "ture": "true", "waht": "what", "wehre": "where", "woudl": "would", "yuo": "you",
}
var tapCommon = strings.Fields("about after again alright also always another anyone because before believe best better big both bring came calling can't change chat check come coming could definitely did didn't doesn't doing don't down each echo enough every everyone exactly feel find fine first follow friend from getting give glad going good great group had happened happy have haven't hello help here hey history home into it's just keep kind know last later leave left let's like little long look looking lot love make many maybe mean meeting message messages might minute more morning most much music name need never new next night nice not now off okay once only open other otherwise our out over people place please point probably put quite read ready really receive remember reply right said same say see send sent serious set show small some something sorry start still maybe stop sure take talk tell text than thank thanks that the their them then there these they thing think this those through time today together tomorrow tonight too touch try type until update use very wait want well went were what when where while which who will wish with won't work working would write wrote yeah years yes yet your you're colour colours favourite organise realise neighbour centre travelling programme queue")

type tapChoice struct {
	text       string
	correction bool
}

func (l *tapLexicon) fix(s string) string {
	if l == nil || s == "" {
		return ""
	}
	low := strings.ToLower(s)
	fix := tapTypos[low]
	if fix == "" || l.has(low) {
		return ""
	}
	for _, word := range strings.Fields(fix) {
		if !l.has(word) {
			return ""
		}
	}
	return styleTapWord(s, fix)
}
func styleTapWord(typed, s string) string {
	if typed == strings.ToUpper(typed) && len(typed) > 1 {
		return strings.ToUpper(s)
	}
	if typed != "" && typed[0] >= 'A' && typed[0] <= 'Z' && s != "" {
		return strings.ToUpper(s[:1]) + s[1:]
	}
	return s
}
func (l *tapLexicon) choices(typed string) []tapChoice {
	if l == nil || len(typed) < 2 {
		return nil
	}
	prefix := strings.ToLower(typed)
	out := make([]tapChoice, 0, 3)
	if fix := l.fix(typed); fix != "" {
		out = append(out, tapChoice{fix, true})
	}
	add := func(candidate string) {
		if len(out) >= 3 || candidate == prefix || !strings.HasPrefix(candidate, prefix) {
			return
		}
		candidate = styleTapWord(typed, candidate)
		for _, v := range out {
			if v.text == candidate {
				return
			}
		}
		out = append(out, tapChoice{candidate, false})
	}
	for _, s := range tapCommon {
		if strings.HasPrefix(s, prefix) && l.has(s) {
			add(s)
		}
	}
	if len(out) == 3 {
		return out
	}
	i := sort.Search(len(l.words), func(i int) bool { return l.words[i].text >= prefix })
	best := make([]lexWord, 0, 3)
	less := func(a, b lexWord) bool {
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if len(a.text) != len(b.text) {
			return len(a.text) < len(b.text)
		}
		return a.text < b.text
	}
	for ; i < len(l.words) && strings.HasPrefix(l.words[i].text, prefix); i++ {
		w := l.words[i]
		if w.text == prefix {
			continue
		}
		dup := false
		for _, v := range out {
			if v.text == styleTapWord(typed, w.text) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		n := sort.Search(len(best), func(j int) bool { return less(w, best[j]) })
		if n >= 3 {
			continue
		}
		best = append(best, lexWord{})
		copy(best[n+1:], best[n:])
		best[n] = w
		if len(best) > 3 {
			best = best[:3]
		}
	}
	for _, w := range best {
		add(w.text)
	}
	return out
}

// Never read or log field contents. Cursor metadata comes only from a freshly
// confirmed cleartext field. Unknown fields get an ordinary non-predictive keyboard.
// The only text ever tracked here is the short suffix entered by this keyboard.
type tapCursor struct {
	node      string
	at, count int
	clear     bool
}

func (c tapCursor) atEnd() bool { return c.clear && c.node != "" && c.at >= 0 && c.at == c.count }

type tapModel struct {
	lex      *tapLexicon
	focus    string
	expected int
	boundary bool
	typed    [maxTypedWord]byte
	n        int
}

func (m *tapModel) reset() {
	clear(m.typed[:])
	m.n = 0
	m.expected = 0
	m.boundary = false
	m.focus = ""
}
func (m *tapModel) word() string         { return string(m.typed[:m.n]) }
func (m *tapModel) choices() []tapChoice { return m.lex.choices(m.word()) }
func (m *tapModel) confirm(c tapCursor) bool {
	if !c.atEnd() {
		m.reset()
		return false
	}
	if m.focus != c.node || m.expected != c.count {
		m.reset()
		m.focus = c.node
		m.expected = c.count
		m.boundary = c.count == 0
	}
	return true
}
func (m *tapModel) key(id string, c tapCursor, send func(string) bool) {
	safe := m.confirm(c)
	if word, ok := strings.CutPrefix(id, "word:"); ok {
		if !safe || !m.boundary || m.n == 0 {
			return
		}
		for _, v := range m.choices() {
			if v.text == word {
				m.replace(word, send)
				return
			}
		}
		return
	}
	if id == "space" && safe && m.boundary && m.n > 0 {
		if word := m.lex.fix(m.word()); word != "" {
			m.replace(word, send)
			return
		}
	}
	if id == "keep" {
		if !safe || m.lex.fix(m.word()) == "" {
			return
		}
		if !send("space") {
			m.reset()
			return
		}
		m.expected++
		clear(m.typed[:])
		m.n = 0
		m.boundary = true
		return
	}
	if !send(id) {
		m.reset()
		return
	}
	if !safe {
		return
	}
	switch id {
	case "space":
		m.expected++
		clear(m.typed[:])
		m.n = 0
		m.boundary = true
	case "bk":
		if m.expected > 0 {
			m.expected--
		}
		if m.n > 0 {
			m.n--
			m.typed[m.n] = 0
		} else {
			m.boundary = m.expected == 0
		}
	case "enter", "left", "right":
		m.reset()
	default:
		if len(id) != 1 {
			m.reset()
			return
		}
		m.expected++
		ch := id[0]
		letter := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch == '\'' && m.n > 0)
		if letter && m.boundary && m.n < len(m.typed) {
			m.typed[m.n] = ch
			m.n++
		} else {
			clear(m.typed[:])
			m.n = 0
			m.boundary = false
		}
	}
}
func (m *tapModel) replace(s string, send func(string) bool) {
	old := m.n
	for i := 0; i < old; i++ {
		if !send("bk") {
			m.reset()
			return
		}
	}
	for _, ch := range s {
		key := string(ch)
		if ch == ' ' {
			key = "space"
		}
		if !send(key) {
			m.reset()
			return
		}
	}
	if !send("space") {
		m.reset()
		return
	}
	m.expected = m.expected - old + len(s) + 1
	clear(m.typed[:])
	m.n = 0
	m.boundary = true
}
