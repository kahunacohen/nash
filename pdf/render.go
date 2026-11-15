// Package pdf renders a list of songs into one PDF song book.
package pdf

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-pdf/fpdf"

	"nash/fonts"
	"nash/library"
	"nash/song"
)

// BookParams describes the song book to render.
type BookParams struct {
	Artist func(*song.Song) string // canonical artist name for a song (TOC grouping)
	Output string                  // PDF file path
	Songs  []*song.Song            // already filtered and sorted
	Sort   library.SortBy          // SortTitle or SortArtist: decides the TOC headings
	TOC    bool                    // title page + table of contents
	Title  string                  // book title on the title page
}

const (
	marginL      = 18.0
	marginR      = 18.0
	marginT      = 16.0
	marginB      = 18.0
	chordPt      = 14.0
	maxUnit      = 3.0 // mm per source column in the progression grid
	progLineH    = 9.5
	progBlankH   = 3.5
	lyricLineH   = 5.2
	lyricStanzaH = 3.0
)

var grey = [3]int{110, 110, 110}

type renderer struct {
	cur      *song.Song // song being drawn, for the "(cont.)" header
	curStart int        // page where cur starts
	f        *fpdf.Fpdf
	links    []int
	p        BookParams
	pages    []int // song start pages from the first pass (nil in the first pass)
	starts   []int // song start pages recorded in this pass
}

// Render writes the song book. It renders twice: the first pass finds the page where each
// song starts, the second pass prints those numbers in the table of contents. The TOC layout
// does not depend on the number values, so both passes paginate the same way.
func Render(p BookParams) error {
	if len(p.Songs) == 0 {
		return fmt.Errorf("no songs to render")
	}
	first, err := renderPass(p, nil)
	if err != nil {
		return err
	}
	second, err := renderPass(p, first.starts)
	if err != nil {
		return err
	}
	for i := range first.starts {
		if first.starts[i] != second.starts[i] {
			return fmt.Errorf("internal error: page numbers changed between passes for %q", p.Songs[i].Title)
		}
	}
	return second.f.OutputFileAndClose(p.Output)
}

func renderPass(p BookParams, pages []int) (*renderer, error) {
	f := fpdf.New("P", "mm", "A4", "")
	f.SetMargins(marginL, marginT, marginR)
	f.SetAutoPageBreak(true, marginB)
	f.AddUTF8FontFromBytes("sans", "", fonts.Sans)
	f.AddUTF8FontFromBytes("sans", "B", fonts.SansBold)
	f.AddUTF8FontFromBytes("sans", "I", fonts.SansOblique)
	f.AddUTF8FontFromBytes("mono", "", fonts.Mono)
	f.SetTitle(p.Title, true)
	f.SetCreator("nash", true)

	r := &renderer{f: f, p: p, pages: pages}
	f.SetHeaderFunc(r.header)
	f.SetFooterFunc(r.footer)
	for range p.Songs {
		r.links = append(r.links, f.AddLink())
	}
	if p.TOC {
		r.titlePage()
		r.toc()
	}
	for i, s := range p.Songs {
		r.song(i, s)
	}
	if err := f.Error(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *renderer) header() {
	if r.cur == nil || r.f.PageNo() <= r.curStart {
		return
	}
	r.font("I", 9, grey)
	r.f.CellFormat(0, 5, r.cur.Title+" (cont.)", "", 1, "R", false, 0, "")
	r.f.Ln(3)
}

func (r *renderer) footer() {
	if r.p.TOC && r.f.PageNo() == 1 {
		return // no number on the title page
	}
	r.f.SetY(-12)
	r.font("", 9, grey)
	r.f.CellFormat(0, 5, strconv.Itoa(r.f.PageNo()), "", 0, "C", false, 0, "")
}

func (r *renderer) font(style string, size float64, color [3]int) {
	r.f.SetFont("sans", style, size)
	r.f.SetTextColor(color[0], color[1], color[2])
}

func (r *renderer) titlePage() {
	f := r.f
	f.AddPage()
	f.SetY(95)
	r.font("B", 32, [3]int{0, 0, 0})
	f.MultiCell(0, 14, r.p.Title, "", "C", false)
	f.Ln(4)
	r.font("", 12, grey)
	n := len(r.p.Songs)
	word := "songs"
	if n == 1 {
		word = "song"
	}
	f.CellFormat(0, 6, fmt.Sprintf("%d %s", n, word), "", 1, "C", false, 0, "")
}

func (r *renderer) toc() {
	f := r.f
	f.AddPage()
	r.font("B", 20, [3]int{0, 0, 0})
	f.CellFormat(0, 10, "Contents", "", 1, "L", false, 0, "")
	f.Ln(3)

	pageW, _ := f.GetPageSize()
	width := pageW - marginL - marginR
	group := ""
	for i, s := range r.p.Songs {
		g := r.tocGroup(s)
		if g != group {
			group = g
			if f.GetY() > 250 {
				f.AddPage()
			}
			f.Ln(2)
			r.font("B", 12, [3]int{0, 0, 0})
			f.CellFormat(0, 7, g, "", 1, "L", false, 0, "")
		}
		num := "0"
		if r.pages != nil {
			num = strconv.Itoa(r.pages[i])
		}
		link := r.links[i]
		r.font("", 11, [3]int{0, 0, 0})
		tw := f.GetStringWidth(s.Title) + 1
		f.CellFormat(tw, 6, s.Title, "", 0, "L", false, link, "")
		used := tw
		if r.p.Sort != library.SortArtist && s.Artist != "" {
			r.font("I", 9, grey)
			aw := f.GetStringWidth(r.p.Artist(s)) + 3
			f.CellFormat(aw, 6, "  "+r.p.Artist(s), "", 0, "L", false, link, "")
			used += aw
		}
		r.font("", 11, [3]int{0, 0, 0})
		nw := f.GetStringWidth("0000")
		rest := width - used - nw
		r.font("", 9, grey)
		dots := ""
		if dw := f.GetStringWidth(" ."); rest > dw {
			dots = strings.Repeat(" .", int((rest-1)/dw))
		}
		f.CellFormat(max(rest, 0), 6, dots, "", 0, "R", false, link, "")
		r.font("", 11, [3]int{0, 0, 0})
		f.CellFormat(nw, 6, num, "", 1, "R", false, link, "")
	}
}

func (r *renderer) tocGroup(s *song.Song) string {
	if r.p.Sort == library.SortArtist {
		if a := r.p.Artist(s); a != "" {
			return a
		}
		return "Unknown artist"
	}
	k := library.TitleSortKey(s)
	ch, _ := utf8.DecodeRuneInString(k)
	if !unicode.IsLetter(ch) {
		return "#"
	}
	return string(unicode.ToUpper(ch))
}

func (r *renderer) song(i int, s *song.Song) {
	f := r.f
	r.cur, r.curStart = s, f.PageNo()+1
	f.AddPage()
	f.SetLink(r.links[i], 0, -1)
	r.starts = append(r.starts, f.PageNo())

	r.font("B", 22, [3]int{0, 0, 0})
	f.MultiCell(0, 10, s.Title, "", "L", false)
	y := f.GetY()
	r.font("I", 13, grey)
	f.CellFormat(0, 7, s.Artist, "", 0, "L", false, 0, "")
	f.SetXY(marginL, y)
	r.font("", 10, grey)
	f.CellFormat(0, 7, infoLine(s), "", 1, "R", false, 0, "")
	pageW, _ := f.GetPageSize()
	f.SetDrawColor(180, 180, 180)
	f.SetLineWidth(0.3)
	f.Line(marginL, f.GetY()+1, pageW-marginR, f.GetY()+1)
	f.Ln(5)

	for _, sec := range s.Sections {
		if sec.Name == "" || len(sec.Lines) == 0 {
			continue
		}
		r.sectionHeading(sec.Name)
		switch strings.ToLower(sec.Name) {
		case "progression":
			r.progression(sec.Lines)
		case "lyrics":
			r.lyrics(sec.Lines, 11)
		default:
			r.lyrics(sec.Lines, 10)
		}
		f.Ln(5)
	}
	r.cur = nil
}

func infoLine(s *song.Song) string {
	var parts []string
	if s.Key != "" {
		parts = append(parts, "Key "+s.Key)
	}
	if s.Tempo > 0 {
		parts = append(parts, fmt.Sprintf("%d BPM", s.Tempo))
	}
	if s.Time != "" {
		parts = append(parts, s.Time)
	}
	if s.Genre != "" {
		parts = append(parts, capitalize(s.Genre))
	}
	if len(s.Feel) > 0 {
		parts = append(parts, strings.Join(s.Feel, ", "))
	}
	return strings.Join(parts, " · ")
}

func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

func (r *renderer) sectionHeading(name string) {
	_, pageH := r.f.GetPageSize()
	if r.f.GetY()+20 > pageH-marginB {
		r.f.AddPage() // keep a heading with at least a little of its content
	}
	r.font("B", 9, grey)
	r.f.CellFormat(0, 5, strings.ToUpper(name), "", 1, "L", false, 0, "")
	r.f.Ln(1)
}

// lyrics draws text lines; a blank line is a stanza break. When the lines do not fit on the
// rest of the page but would fit in two columns, they are split at the stanza break that
// balances the columns best, so a song stays on one page.
func (r *renderer) lyrics(lines []string, size float64) {
	f := r.f
	pageW, pageH := f.GetPageSize()
	width := pageW - marginL - marginR
	r.font("", size, [3]int{0, 0, 0})
	avail := pageH - marginB - f.GetY()
	if r.textHeight(lines, width) > avail {
		colW := (width - 8) / 2
		best, bestH := -1, 0.0
		for i, l := range lines {
			if strings.TrimSpace(l) != "" {
				continue
			}
			h := max(r.textHeight(lines[:i], colW), r.textHeight(lines[i+1:], colW))
			if best < 0 || h < bestH {
				best, bestH = i, h
			}
		}
		if best >= 0 && bestH <= avail {
			top := f.GetY()
			r.textLines(lines[:best], marginL, colW, size)
			leftEnd := f.GetY()
			f.SetY(top)
			r.textLines(lines[best+1:], marginL+colW+8, colW, size)
			f.SetY(max(leftEnd, f.GetY()))
			return
		}
	}
	r.textLines(lines, marginL, width, size)
}

// textHeight is the height textLines would use, with the current font.
func (r *renderer) textHeight(lines []string, w float64) float64 {
	h := 0.0
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			h += lyricStanzaH
			continue
		}
		h += float64(len(r.f.SplitText(l, w))) * lyricLineH
	}
	return h
}

func (r *renderer) textLines(lines []string, x, w, size float64) {
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			r.f.Ln(lyricStanzaH)
			continue
		}
		r.font("", size, [3]int{0, 0, 0}) // the header of a new page changes the font
		r.f.SetX(x)
		r.f.MultiCell(w, lyricLineH, l, "", "L", false)
	}
}
