package pdf

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Markdown in plain (non-fenced) sections such as `## Notes` or `## Bass`. Each source line is
// printed as its own line: lines are not joined into paragraphs, because song notes are
// written one reminder per line.

const listIndent = 5.0 // mm per list level, and from the list marker to the item text

var (
	headingRe = regexp.MustCompile(`^#{3,6}\s+(.*?)(?:\s+#+)?\s*$`)
	bulletRe  = regexp.MustCompile(`^[-*+]\s+(.*)$`)
	orderedRe = regexp.MustCompile(`^(\d{1,9})[.)]\s+(.*)$`)
	linkColor = [3]int{30, 70, 160}
)

// run is a piece of a line with one style.
type run struct {
	bold   bool
	italic bool
	text   string
	url    string // link target; empty when the run is not a link
}

// markdown draws the lines of a plain section, with the inline styles and lists of Markdown.
func (r *renderer) markdown(lines []string, size float64) {
	for _, l := range lines {
		l = strings.ReplaceAll(l, "\t", "    ")
		body := strings.TrimLeft(l, " ")
		if body == "" {
			r.f.Ln(lyricStanzaH)
			continue
		}
		level := float64((len(l) - len(body)) / 2)
		x := marginL + level*listIndent
		if m := headingRe.FindStringSubmatch(body); m != nil {
			r.writeRuns(parseInline(m[1], true, false), marginL, "", size)
		} else if m := bulletRe.FindStringSubmatch(body); m != nil {
			r.writeRuns(parseInline(m[1], false, false), x, "•", size)
		} else if m := orderedRe.FindStringSubmatch(body); m != nil {
			r.writeRuns(parseInline(m[2], false, false), x, m[1]+".", size)
		} else {
			r.writeRuns(parseInline(body, false, false), marginL, "", size)
		}
	}
}

// writeRuns draws one line that starts at x. A non-empty marker is drawn at x and the text
// starts listIndent after it; wrapped lines align with the text, not with the marker.
func (r *renderer) writeRuns(runs []run, x float64, marker string, size float64) {
	f := r.f
	left := x
	if marker != "" {
		left = x + listIndent
	}
	f.SetLeftMargin(left)
	f.SetX(x)
	if marker != "" {
		r.font("", size, black)
		f.CellFormat(listIndent, lyricLineH, marker, "", 0, "L", false, 0, "")
	}
	for _, rn := range runs {
		style := ""
		if rn.bold {
			style = "B"
		} else if rn.italic {
			style = "I" // no bold-oblique font is embedded, so bold wins
		}
		if rn.url != "" {
			r.font(style+"U", size, linkColor)
			f.WriteLinkString(lyricLineH, rn.text, rn.url)
			continue
		}
		r.font(style, size, black)
		f.Write(lyricLineH, rn.text)
	}
	f.SetLeftMargin(marginL)
	f.Ln(lyricLineH)
}

// parseInline splits Markdown inline text into styled runs: `code`, **bold**, __bold__,
// *italic*, _italic_, ***both***, [text](url) and backslash escapes. A marker without a
// matching closer is printed as it is.
func parseInline(s string, bold, italic bool) []run {
	var runs []run
	var buf strings.Builder
	emit := func(rs ...run) {
		for _, rn := range rs {
			if rn.text == "" {
				continue
			}
			if n := len(runs); n > 0 && runs[n-1].bold == rn.bold && runs[n-1].italic == rn.italic && runs[n-1].url == rn.url {
				runs[n-1].text += rn.text
				continue
			}
			runs = append(runs, rn)
		}
	}
	flush := func() {
		emit(run{bold: bold, italic: italic, text: buf.String()})
		buf.Reset()
	}

	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]):
			buf.WriteByte(s[i+1])
			i += 2
			continue
		case c == '`':
			n := runLen(s, i, '`')
			if end := findCodeEnd(s, i+n, n); end >= 0 {
				code := s[i+n : end]
				if len(code) > 1 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.TrimSpace(code) != "" {
					code = code[1 : len(code)-1]
				}
				buf.WriteString(code)
				i = end + n
				continue
			}
			buf.WriteString(s[i : i+n])
			i += n
			continue
		case c == '[':
			if text, url, end, ok := parseLink(s, i); ok {
				flush()
				for _, rn := range parseInline(text, bold, italic) {
					rn.url = url
					emit(rn)
				}
				i = end
				continue
			}
		case c == '*' || c == '_':
			n := runLen(s, i, c)
			if n <= 3 && canOpen(s, i, n, c) {
				if end := findEmphEnd(s, i+n, n, c); end >= 0 {
					flush()
					emit(parseInline(s[i+n:end], bold || n >= 2, italic || n != 2)...)
					i = end + n
					continue
				}
			}
			buf.WriteString(s[i : i+n])
			i += n
			continue
		}
		buf.WriteByte(c)
		i++
	}
	flush()
	return runs
}

// runLen is the number of times c repeats in s from i.
func runLen(s string, i int, c byte) int {
	n := 0
	for i+n < len(s) && s[i+n] == c {
		n++
	}
	return n
}

// findCodeEnd returns the start of the first run of exactly n backticks at or after i, or -1.
func findCodeEnd(s string, i, n int) int {
	for i < len(s) {
		if s[i] != '`' {
			i++
			continue
		}
		k := runLen(s, i, '`')
		if k == n {
			return i
		}
		i += k
	}
	return -1
}

// canOpen reports whether the run of n c's at i can start emphasis: text follows it without
// a space, and an underscore is not inside a word (snake_case stays as it is).
func canOpen(s string, i, n int, c byte) bool {
	if i+n >= len(s) || s[i+n] == ' ' {
		return false
	}
	return c != '_' || !wordBefore(s, i)
}

// findEmphEnd returns the start of the closing run of exactly n c's at or after i, or -1.
func findEmphEnd(s string, i, n int, c byte) int {
	for i < len(s) {
		switch {
		case s[i] == '\\':
			i += 2
			continue
		case s[i] == '`':
			k := runLen(s, i, '`')
			if end := findCodeEnd(s, i+k, k); end >= 0 {
				i = end + k // a marker inside a code span does not close
				continue
			}
			i += k
			continue
		case s[i] != c:
			i++
			continue
		}
		k := runLen(s, i, c)
		if k == n && s[i-1] != ' ' && (c != '_' || !wordAfter(s, i+k)) {
			return i
		}
		i += k
	}
	return -1
}

// parseLink parses [text](url) at i. It returns the index after the closing bracket.
func parseLink(s string, i int) (text, url string, end int, ok bool) {
	j := strings.Index(s[i:], "](")
	if j < 0 {
		return "", "", 0, false
	}
	j += i
	k := strings.IndexByte(s[j+2:], ')')
	if k < 0 {
		return "", "", 0, false
	}
	k += j + 2
	url = strings.TrimSpace(s[j+2 : k])
	if url == "" || strings.ContainsAny(url, " ") {
		return "", "", 0, false
	}
	return s[i+1 : j], url, k + 1, true
}

func wordBefore(s string, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return i > 0 && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func wordAfter(s string, i int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:])
	return i < len(s) && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func isASCIIPunct(c byte) bool {
	return c < utf8.RuneSelf && unicode.IsPunct(rune(c)) || strings.IndexByte("$+<=>^`|~", c) >= 0
}
