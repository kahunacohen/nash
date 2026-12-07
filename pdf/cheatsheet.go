package pdf

import (
	"fmt"
	"strings"

	"nash/song"
	"nash/theory"
)

// CheatSheet is a reference page printed before the first song.
type CheatSheet string

const (
	CheatKeys     CheatSheet = "keys"
	CheatNotation CheatSheet = "notation"
	CheatScales   CheatSheet = "scales"
)

// AllCheatSheets is the order the sheets are printed in.
var AllCheatSheets = []CheatSheet{CheatNotation, CheatScales, CheatKeys}

// Title is the sheet's heading and its table-of-contents entry.
func (c CheatSheet) Title() string {
	switch c {
	case CheatNotation:
		return "Notation legend"
	case CheatScales:
		return "Scales and degrees"
	case CheatKeys:
		return "Chords in every key"
	}
	return string(c)
}

// ParseCheatSheets reads names like "notation", "scales", "keys" or "all". The result is in
// print order, without duplicates.
func ParseCheatSheets(names []string) ([]CheatSheet, error) {
	want := map[CheatSheet]bool{}
	for _, n := range names {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "all" {
			for _, c := range AllCheatSheets {
				want[c] = true
			}
			continue
		}
		valid := false
		for _, c := range AllCheatSheets {
			if CheatSheet(n) == c {
				want[c], valid = true, true
			}
		}
		if !valid {
			return nil, fmt.Errorf("unknown cheat sheet %q (use notation, scales, keys or all)", n)
		}
	}
	var out []CheatSheet
	for _, c := range AllCheatSheets {
		if want[c] {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *renderer) cheatSheet(c CheatSheet) error {
	r.font("B", 20, black)
	r.f.CellFormat(0, 10, c.Title(), "", 1, "L", false, 0, "")
	r.f.Ln(3)
	switch c {
	case CheatNotation:
		r.notationSheet()
	case CheatScales:
		return r.scalesSheet()
	case CheatKeys:
		return r.keysSheet()
	}
	return nil
}

// paragraph prints wrapped text at the current position.
func (r *renderer) paragraph(text string) {
	r.font("", 10, black)
	r.f.MultiCell(0, 5, text, "", "L", false)
	r.f.Ln(2)
}

func (r *renderer) subheading(text string) {
	r.f.Ln(2)
	r.font("B", 12, black)
	r.f.CellFormat(0, 7, text, "", 1, "L", false, 0, "")
	r.f.Ln(1)
}

// notationSheet lists every symbol nash prints, drawn the same way as in the songs.
func (r *renderer) notationSheet() {
	f := r.f
	r.paragraph("Numbers are scale degrees in the key of the song. In a minor key, 1 is the minor " +
		"tonic: in Bm, 1− is Bm, 4− is Em, 6 is G and 5⁷ is F#7.")

	type row struct {
		draw    func(x, base float64)
		meaning string
	}
	chord := func(s string) func(x, base float64) {
		c := song.ParseChord(s)
		return func(x, base float64) { r.chord(x, base, c) }
	}
	split := func(s string) func(x, base float64) {
		t := song.TokenizeLine(s)[0]
		lead := float64(t.Items[0].Col-t.Col) * maxUnit // the "[" column, which prints nothing
		return func(x, base float64) { r.splitBar(t, x-lead, base, maxUnit) }
	}
	text := func(style string, size float64, color [3]int, s string) func(x, base float64) {
		return func(x, base float64) {
			r.font(style, size, color)
			f.Text(x, base, s)
		}
	}
	rows := []row{
		{func(x, b float64) { r.sectionBox(x, b, 3, "V") }, "Section: I intro, V verse, C chorus, B bridge, S solo, O outro"},
		{chord("1"), "Major chord on degree 1"},
		{chord("1-"), "Minor chord"},
		{chord("57"), "Dominant 7th"},
		{chord("6^7"), "Major 7th"},
		{chord("2-7"), "Minor 7th"},
		{chord("7o"), "Diminished"},
		{chord("7ø"), "Half-diminished (minor 7th with a flat 5th)"},
		{chord("5+"), "Augmented"},
		{chord("5sus4"), "Suspended 4th"},
		{chord("b7"), "Flat degree (♯ for a sharp degree)"},
		{chord("4/1"), "Slash chord: 4 with 1 in the bass"},
		{split("[1 4]"), "Two chords in one bar, two beats each in 4/4"},
		{split("[1 . . 4]"), "Each dot is one more beat: 1 for three beats, 4 for one"},
		{chord("<4>"), "Diamond: hit the chord once and let it ring for the whole bar"},
		{func(x, b float64) { r.hold(r.chord(x, b, song.ParseChord("<4>")), x+14, b) }, "Tie and dash: the chord keeps ringing through the next bar"},
		{text("B", chordPt, black, "%"), "Repeat the previous bar"},
		{func(x, b float64) { r.barLines(x+2, b, false); r.barLines(x+8, b, true) }, "Bar line, double bar line"},
		{func(x, b float64) { r.repeat(x+2, b, true); r.repeat(x+12, b, false) }, "Repeat the bars between the signs"},
		{text("I", 9, grey, "(3x)"), "A note, for example how many times to play a part"},
	}

	_, pageH := f.GetPageSize()
	colMeaning := marginL + 32
	r.font("B", 9, grey)
	y := f.GetY()
	f.Text(marginL, y+4, "SYMBOL")
	f.Text(colMeaning, y+4, "MEANING")
	f.SetY(y + 7)
	for _, rw := range rows {
		if f.GetY()+10 > pageH-marginB {
			f.AddPage()
		}
		y := f.GetY()
		base := y + 6.5
		rw.draw(marginL, base)
		r.font("", 10, black)
		f.Text(colMeaning, base, rw.meaning)
		f.SetY(y + 10)
	}
}

// scalesSheet shows the step patterns and the chord on each degree.
func (r *renderer) scalesSheet() error {
	type scale struct {
		example []string
		name    string
		steps   []string
	}
	cMajor, err := theory.Scale("C", theory.Major)
	if err != nil {
		return err
	}
	aMinor, err := theory.Scale("A", theory.Minor)
	if err != nil {
		return err
	}
	aHarm, err := theory.HarmonicMinor("A")
	if err != nil {
		return err
	}
	r.paragraph("W is a whole step (2 frets), H is a half step (1 fret). The 8th note is the 1 again.")
	for _, sc := range []scale{
		{name: "Major", steps: theory.Steps[theory.Major], example: cMajor},
		{name: "Natural minor", steps: theory.Steps[theory.Minor], example: aMinor},
		{name: "Harmonic minor (natural minor with a raised 7th)", steps: theory.HarmonicMinorSteps, example: aHarm},
	} {
		r.subheading(sc.name)
		r.stepRow(sc.steps, sc.example)
	}

	r.subheading("Chords on each degree")
	cChords, err := theory.Chords("C", theory.Major)
	if err != nil {
		return err
	}
	aChords, err := theory.Chords("A", theory.Minor)
	if err != nil {
		return err
	}
	r.degreeRow("Major", theory.Degrees[theory.Major], "in C", cChords)
	r.degreeRow("Minor", theory.Degrees[theory.Minor], "in Am", aChords)
	r.f.Ln(2)
	r.paragraph("In a minor key, the 5 chord is often major or a dominant 7th (5 or 5⁷), taken from " +
		"harmonic minor: in Am, 5⁷ is E7. It pulls strongly back to 1−.")
	return nil
}

// stepRow prints degrees 1-8 with the step between each pair, and an example scale under them.
func (r *renderer) stepRow(steps, example []string) {
	f := r.f
	const gap = 20.0
	y := f.GetY()
	for i := 0; i <= 7; i++ {
		x := marginL + float64(i)*gap
		r.font("B", 13, black)
		f.Text(x, y+5, fmt.Sprint(i+1))
		r.font("", 10, black)
		f.Text(x, y+11, displayNote(example[i%7]))
		if i < 7 {
			r.font("B", 9, grey)
			f.Text(x+gap/2-1, y+2, steps[i])
		}
	}
	f.SetY(y + 15)
}

// degreeRow prints the Nashville chords on degrees 1-7, with the letter chords of one key under them.
func (r *renderer) degreeRow(label string, degrees []string, keyLabel string, letters []string) {
	f := r.f
	const first, gap = 32.0, 18.0
	y := f.GetY()
	r.font("B", 11, black)
	f.Text(marginL, y+6, label)
	r.font("I", 9, grey)
	f.Text(marginL, y+12, keyLabel)
	for i, d := range degrees {
		x := marginL + first + float64(i)*gap
		r.chord(x, y+6, song.ParseChord(d))
		r.font("", 10, black)
		f.Text(x, y+12, displayNote(letters[i]))
	}
	f.SetY(y + 17)
}

// keysSheet has one table for the major keys and one for the minor keys.
func (r *renderer) keysSheet() error {
	r.paragraph("The chord on each degree, in every key. Read a chart in the song's key across one row.")
	if err := r.keyTable(theory.Major); err != nil {
		return err
	}
	r.f.Ln(4)
	return r.keyTable(theory.Minor)
}

func (r *renderer) keyTable(m theory.Mode) error {
	f := r.f
	const keyW, colW, rowH = 18.0, 19.0, 6.6
	title := "Major keys"
	if m == theory.Minor {
		title = "Minor keys"
	}
	r.subheading(title)

	y := f.GetY()
	f.SetDrawColor(200, 200, 200)
	f.SetLineWidth(0.2)
	for i, d := range theory.Degrees[m] {
		r.chord(marginL+keyW+float64(i)*colW+2, y+5.5, song.ParseChord(d))
	}
	if m == theory.Minor {
		r.chord(marginL+keyW+7*colW+2, y+5.5, song.ParseChord("57"))
	}
	y += 8
	tableW := keyW + 7*colW
	if m == theory.Minor {
		tableW += colW
	}
	f.Line(marginL, y, marginL+tableW, y)

	for row, k := range theory.Keys[m] {
		chords, err := theory.Chords(k, m)
		if err != nil {
			return err
		}
		if m == theory.Minor {
			five, err := theory.HarmonicFive(k)
			if err != nil {
				return err
			}
			chords = append(chords, five)
		}
		if row%2 == 1 {
			f.SetFillColor(245, 245, 245)
			f.Rect(marginL, y, tableW, rowH, "F")
		}
		base := y + rowH - 1.8
		name := displayNote(k)
		if m == theory.Minor {
			name += "m"
		}
		r.font("B", 10, black)
		f.Text(marginL+1, base, name)
		r.font("", 10, black)
		for i, c := range chords {
			f.Text(marginL+keyW+float64(i)*colW+2, base, displayNote(c))
		}
		y += rowH
	}
	f.SetY(y)
	return nil
}

// displayNote prints accidentals as ♭ and ♯ ("Bb" → "B♭", "F#m" → "F♯m").
func displayNote(s string) string {
	if len(s) < 2 {
		return s
	}
	return s[:1] + strings.NewReplacer("b", "♭", "#", "♯").Replace(s[1:])
}
