package pdf

import (
	"strings"
	"unicode/utf8"

	"github.com/go-pdf/fpdf"

	"nash/song"
)

// progression draws the Nashville chart. Each token is placed at its source column times a
// fixed unit, so the columns the author lined up in the Markdown stay lined up in the PDF.
func (r *renderer) progression(lines []string) {
	f := r.f
	pageW, pageH := f.GetPageSize()
	width := pageW - marginL - marginR

	tokens := make([][]song.Token, len(lines))
	maxCols := 1.0
	for i, l := range lines {
		tokens[i] = song.TokenizeLine(l)
		for _, t := range tokens[i] {
			n := float64(t.Col + utf8.RuneCountInString(t.Text))
			if t.Kind == song.TokenAnnotation {
				n = float64(t.Col) + float64(utf8.RuneCountInString(t.Text))*0.6 // annotations use a smaller font
			}
			maxCols = max(maxCols, n)
		}
	}
	unit := min(maxUnit, width/maxCols)

	for _, toks := range tokens {
		if len(toks) == 0 {
			f.SetY(f.GetY() + progBlankH)
			continue
		}
		if f.GetY()+progLineH > pageH-marginB {
			f.AddPage()
		}
		y := f.GetY()
		base := y + 6.5
		held := 0.0 // where the last chord or hold on this line ends; 0 if there is none
		for _, t := range toks {
			x := marginL + float64(t.Col)*unit
			switch t.Kind {
			case song.TokenSection:
				r.sectionBox(x, base, unit, t.Text)
			case song.TokenChord:
				held = r.chord(x, base, t.Chord)
			case song.TokenSplitBar:
				held = r.splitBar(t, x, base, unit)
			case song.TokenTie:
				from := held
				if from == 0 {
					from = x - tieLeadIn // the chord is on an earlier line
				}
				held = r.hold(from, x, base)
			case song.TokenBar:
				r.barLines(x+unit/2, base, false)
			case song.TokenDoubleBar:
				r.barLines(x+unit, base, true)
			case song.TokenRepeatStart:
				r.repeat(x+1.5*unit, base, true)
			case song.TokenRepeatEnd:
				r.repeat(x+1.5*unit, base, false)
			case song.TokenRepeatBar:
				r.font("B", chordPt, black)
				f.Text(x, base, "%")
			case song.TokenAnnotation:
				r.font("I", 9, grey)
				f.Text(x, base, t.Text)
			default:
				r.font("", 12, black)
				f.Text(x, base, t.Text)
			}
		}
		f.SetY(y + progLineH)
	}
}

// sectionBox draws a section letter (I, V, C, ...) in a box, like |V| in the source.
func (r *renderer) sectionBox(x, base, unit float64, label string) {
	f := r.f
	r.font("B", 11, black)
	w := max(3*unit, f.GetStringWidth(label)+3)
	h := 6.5
	f.SetDrawColor(0, 0, 0)
	f.SetLineWidth(0.4)
	f.Rect(x, base-5, w, h, "D")
	f.Text(x+(w-f.GetStringWidth(label))/2, base, label)
}

const splitGap = 0.6 // mm, the least space between items in a split bar

const (
	dashW     = 3.4 // mm, the dash of a held bar
	tieLeadIn = 3.0 // mm, the tie into a held bar whose chord is on an earlier line
)

// hold draws a held bar: a tie that starts at from, and a dash at x (moved right if from is too
// close). It returns where the dash ends.
func (r *renderer) hold(from, x, base float64) float64 {
	f := r.f
	x = max(x, from+dashW)
	f.SetDrawColor(0, 0, 0)
	f.SetLineWidth(0.3)
	tieY := base + 0.3
	to := x + 0.8
	f.Curve(from+0.3, tieY, (from+to)/2, tieY+2.6, to, tieY, "D")
	f.SetLineWidth(0.7)
	f.Line(x, base-1.8, x+dashW, base-1.8)
	return x + dashW
}

// splitBar draws the chords and beat dots of one bar, starting at x, with one line under them
// all. Each item keeps its source column, unless that would overlap the item before it. It returns
// where the bar ends.
func (r *renderer) splitBar(t song.Token, x, base, unit float64) float64 {
	f := r.f
	at := func(col int) float64 { return x + float64(col-t.Col)*unit }
	start := x
	if len(t.Items) > 0 {
		start = at(t.Items[0].Col)
	}
	end := start
	for i, it := range t.Items {
		ix := at(it.Col)
		if i > 0 {
			ix = max(ix, end+splitGap) // a chord can be wider than its columns: "6-..5"
		}
		switch it.Kind {
		case song.TokenChord:
			end = max(end, r.chord(ix, base, it.Chord))
		case song.TokenBeat:
			end = max(end, r.beatDots(ix, base, unit, len(it.Text)))
		default:
			r.font("", 12, black)
			f.Text(ix, base, it.Text)
			end = max(end, ix+f.GetStringWidth(it.Text))
		}
	}
	f.SetDrawColor(0, 0, 0)
	f.SetLineWidth(0.4)
	f.Line(start-0.3, base+1.8, end+0.3, base+1.8)
	return end
}

// beatDots draws n beat dots, one per source column from x, and returns where the last one ends.
func (r *renderer) beatDots(x, base, unit float64, n int) float64 {
	f := r.f
	f.SetFillColor(0, 0, 0)
	const radius = 0.55
	cx := x + unit/2
	for range n {
		f.Circle(cx, base-1.6, radius, "F")
		cx += unit
	}
	return cx - unit + radius
}

// chord draws one chord: ♭6, 1−, 6△7 and 5⁷ (△ and extension raised), 4/1, and a diamond
// around it when c.Diamond is set. It returns the x where the chord ends.
func (r *renderer) chord(x, base float64, c *song.Chord) float64 {
	f := r.f
	if c.Diamond {
		const pad, halfH = 3.0, 4.6 // mm; the pad keeps the chord's corners inside the diamond
		left := x
		inner := *c
		inner.Diamond = false
		right := r.chord(x+pad, base, &inner) + pad
		cx, cy := (left+right)/2, base-1.8
		f.SetDrawColor(0, 0, 0)
		f.SetLineWidth(0.3)
		f.Polygon([]fpdf.PointType{{X: left, Y: cy}, {X: cx, Y: cy - halfH}, {X: right, Y: cy}, {X: cx, Y: cy + halfH}}, "D")
		return right
	}
	put := func(style string, size, dy float64, s string) {
		r.font(style, size, black)
		f.Text(x, base+dy, s)
		x += f.GetStringWidth(s)
	}
	accidental := func(a string) string {
		return strings.NewReplacer("b", "♭", "#", "♯").Replace(a)
	}
	if c.Accidental != "" {
		put("", 11, -1.6, accidental(c.Accidental))
	}
	put("B", chordPt, 0, c.Root)
	if c.Minor {
		put("B", chordPt, 0, "−")
	}
	if c.Quality != "" {
		put("", 9, -3.2, strings.ReplaceAll(c.Quality, "o", "°"))
	}
	if c.Major {
		put("", 9, -3.2, "△")
	}
	if c.Extension != "" {
		put("B", 8, -3.2, c.Extension)
	}
	if c.Sus != "" {
		put("", 8, -3.2, c.Sus)
	}
	if c.Bass != "" {
		put("B", chordPt, 0, "/")
		if c.BassAccidental != "" {
			put("", 9, -1.4, accidental(c.BassAccidental))
		}
		put("B", 12, 0, c.Bass)
	}
	return x
}

// barLines draws | (single) or || (double) centred on cx.
func (r *renderer) barLines(cx, base float64, double bool) {
	f := r.f
	f.SetDrawColor(0, 0, 0)
	f.SetLineWidth(0.3)
	top, bottom := base-5.5, base+1.5
	if double {
		f.Line(cx-0.6, top, cx-0.6, bottom)
		f.Line(cx+0.6, top, cx+0.6, bottom)
		return
	}
	f.Line(cx, top, cx, bottom)
}

// repeat draws a repeat sign centred on cx: ||: when start is true, :|| otherwise.
func (r *renderer) repeat(cx, base float64, start bool) {
	f := r.f
	f.SetDrawColor(0, 0, 0)
	f.SetFillColor(0, 0, 0)
	top, bottom := base-5.5, base+1.5
	dir := 1.0
	if !start {
		dir = -1
	}
	f.SetLineWidth(0.8)
	f.Line(cx-1.2*dir, top, cx-1.2*dir, bottom)
	f.SetLineWidth(0.25)
	f.Line(cx-0.1*dir, top, cx-0.1*dir, bottom)
	dotX := cx + 1.0*dir
	f.Circle(dotX, base-3.3, 0.45, "F")
	f.Circle(dotX, base-0.7, 0.45, "F")
}
