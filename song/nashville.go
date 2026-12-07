package song

import (
	"regexp"
	"strings"
)

// TokenKind is the type of one item in a progression line.
type TokenKind string

const (
	TokenAnnotation  TokenKind = "annotation"   // (3x), (Repeat & Fade)
	TokenBar         TokenKind = "bar"          // |
	TokenBeat        TokenKind = "beat"         // . or .. inside a split bar, alone or after a chord: one beat per dot
	TokenChord       TokenKind = "chord"        // 1-, 6^7, 57, b7, 4/1
	TokenDoubleBar   TokenKind = "double-bar"   // ||
	TokenRepeatBar   TokenKind = "repeat-bar"   // %
	TokenRepeatEnd   TokenKind = "repeat-end"   // :||
	TokenRepeatStart TokenKind = "repeat-start" // ||:
	TokenSection     TokenKind = "section"      // |I| |V| |C| ...
	TokenSplitBar    TokenKind = "split-bar"    // [1 4], [1 . . 4]: several chords in one bar
	TokenText        TokenKind = "text"         // anything not recognised
	TokenTie         TokenKind = "tie"          // _: hold the previous chord through this bar, without hitting it again
)

// Chord is a parsed Nashville chord. See the chord grammar in README.md.
type Chord struct {
	Accidental     string // "", "b" or "#"
	Bass           string // slash bass degree, "" if none
	BassAccidental string
	Diamond        bool   // <1>: hit once and let it ring
	Extension      string // "7", "9", "11", ...
	Major          bool   // ^ (drawn as △)
	Minor          bool   // -
	Quality        string // "", "o", "ø", "+"
	Root           string // "1".."7"
	Sus            string // "", "sus", "sus2", "sus4"
}

// Token is one item in a progression line. Col is its 0-based start column in the source line,
// so the renderer can keep the alignment the author typed.
type Token struct {
	Chord *Chord
	Col   int
	Items []Token // the chords and beats of a split bar, each with its own Col
	Kind  TokenKind
	Text  string
}

// Beats returns the number of beats a split bar spells out: one per chord plus one per dot.
// ok is false when the bar has no dots, which means its chords split the bar evenly.
func (t Token) Beats() (n int, ok bool) {
	for _, it := range t.Items {
		switch it.Kind {
		case TokenChord:
			n++
		case TokenBeat:
			n += len(it.Text)
			ok = true
		}
	}
	return n, ok
}

// Closed reports whether a split bar has its closing bracket.
func (t Token) Closed() bool {
	return t.Kind != TokenSplitBar || strings.HasSuffix(t.Text, "]")
}

var (
	beatRe    = regexp.MustCompile(`^\.+$`)
	chordRe   = regexp.MustCompile(`^([b#]?)([1-7])(-?)(\^|o|ø|\+)?(sus[24]?)?(\d{1,2})?(?:/([b#]?)([1-7]))?$`)
	sectionRe = regexp.MustCompile(`^\|([A-Za-z0-9]{1,3})\|$`)
)

// ParseChord parses one chord token, or returns nil if it does not match the grammar.
// A chord in angle brackets, such as <1>, is a diamond.
func ParseChord(s string) *Chord {
	inner, diamond := strings.CutPrefix(s, "<")
	if diamond {
		var closed bool
		if inner, closed = strings.CutSuffix(inner, ">"); !closed {
			return nil
		}
	}
	m := chordRe.FindStringSubmatch(inner)
	if m == nil {
		return nil
	}
	c := &Chord{Accidental: m[1], Root: m[2], Minor: m[3] == "-", Sus: m[5], Extension: m[6], Bass: m[8], BassAccidental: m[7], Diamond: diamond}
	if m[4] == "^" {
		c.Major = true
	} else {
		c.Quality = m[4]
	}
	return c
}

// TokenizeLine splits one progression line into tokens.
// Words inside parentheses are joined into one annotation token. Words inside square brackets
// are joined into one split-bar token, whose Items are its chords and beats.
func TokenizeLine(line string) []Token {
	var toks []Token
	runes := []rune(line)
	i := 0
	for i < len(runes) {
		if isSpace(runes[i]) {
			i++
			continue
		}
		start := i
		switch runes[i] {
		case '(', '[':
			end := closing(runes[i])
			for i < len(runes) && runes[i] != end {
				i++
			}
			if i < len(runes) {
				i++
			}
			if runes[start] == '[' {
				toks = append(toks, splitBar(runes, start, i))
				continue
			}
		default:
			for i < len(runes) && !isSpace(runes[i]) {
				i++
			}
		}
		toks = append(toks, classify(string(runes[start:i]), start))
	}
	return toks
}

func isSpace(r rune) bool { return r == ' ' || r == '\t' }

func closing(open rune) rune {
	if open == '(' {
		return ')'
	}
	return ']'
}

// splitBar builds the split-bar token for runes[start:end], which starts with '['.
func splitBar(runes []rune, start, end int) Token {
	t := Token{Col: start, Kind: TokenSplitBar, Text: string(runes[start:end])}
	inner := end
	if runes[end-1] == ']' {
		inner--
	}
	i := start + 1
	for i < inner {
		if isSpace(runes[i]) {
			i++
			continue
		}
		// A word is split where dots start and stop, so "6-..5" is 6-, two beats, 5. No chord
		// contains a dot, so the split cannot break a chord.
		ws := i
		dots := runes[i] == '.'
		for i < inner && !isSpace(runes[i]) && (runes[i] == '.') == dots {
			i++
		}
		t.Items = append(t.Items, splitBarItem(string(runes[ws:i]), ws))
	}
	return t
}

func splitBarItem(w string, col int) Token {
	it := Token{Col: col, Text: w}
	if beatRe.MatchString(w) {
		it.Kind = TokenBeat
	} else if c := ParseChord(w); c != nil {
		it.Kind, it.Chord = TokenChord, c
	} else {
		it.Kind = TokenText
	}
	return it
}

func classify(w string, col int) Token {
	t := Token{Col: col, Text: w}
	switch {
	case strings.HasPrefix(w, "("):
		t.Kind = TokenAnnotation
	case w == "||:":
		t.Kind = TokenRepeatStart
	case w == ":||":
		t.Kind = TokenRepeatEnd
	case w == "||":
		t.Kind = TokenDoubleBar
	case w == "|":
		t.Kind = TokenBar
	case w == "%":
		t.Kind = TokenRepeatBar
	case w == "_":
		t.Kind = TokenTie
	case sectionRe.MatchString(w):
		t.Kind = TokenSection
		t.Text = sectionRe.FindStringSubmatch(w)[1]
	default:
		if c := ParseChord(w); c != nil {
			t.Kind, t.Chord = TokenChord, c
		} else {
			t.Kind = TokenText
		}
	}
	return t
}
