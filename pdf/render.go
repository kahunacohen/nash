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
	Artist      func(*song.Song) string // canonical artist name for a song (TOC grouping)
	CheatSheets []CheatSheet            // pages after the contents, before the first song
	Output      string                  // PDF file path
	Songs       []*song.Song            // already filtered and sorted
	Sort        library.SortBy          // SortTitle or SortArtist: decides the TOC headings
	Title       string                  // book title on the title page
	TOC         bool                    // print the table of contents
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

var (
	black = [3]int{0, 0, 0}
	grey  = [3]int{110, 110, 110}
)

// renderer draws one pass of the book. The book's items are the cheat sheets, then the songs;
// links, pages and starts are indexed by item.
type renderer struct {
	cur      *song.Song // song being drawn, for the "(cont.)" header
	curStart int        // page where cur starts
	f        *fpdf.Fpdf
	links    []int
	p        BookParams
	pages    []int // item start pages from the first pass (nil in the first pass)
	starts   []int // item start pages recorded in this pass
}

// Render writes the song book. It renders twice: the first pass finds the page where each
// item starts, the second pass prints those numbers in the table of contents. The TOC layout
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
			return fmt.Errorf("internal error: page numbers changed between passes (item %d)", i)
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
	f.SetTitle(p.Title, true)
	f.SetCreator("nash", true)

	r := &renderer{f: f, p: p, pages: pages}
	f.SetHeaderFunc(r.header)
	f.SetFooterFunc(r.footer)
	for range len(p.CheatSheets) + len(p.Songs) {
		r.links = append(r.links, f.AddLink())
	}
	r.titlePage()
	if p.TOC {
		r.toc()
	}
	for i, cs := range p.CheatSheets {
		r.startItem(i)
		if err := r.cheatSheet(cs); err != nil {
			return nil, err
		}
	}
	for i, s := range p.Songs {
		r.song(len(p.CheatSheets)+i, s)
	}
	if err := f.Error(); err != nil {
		return nil, err
	}
	return r, nil
}

// startItem starts item i on a new page and records where it starts.
func (r *renderer) startItem(i int) {
	r.f.AddPage()
	r.f.SetLink(r.links[i], 0, -1)
	r.starts = append(r.starts, r.f.PageNo())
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
	if r.f.PageNo() == 1 {
		return // no number on the title page
	}
	r.f.SetY(-12)
	r.f.SetX(marginL) // a page break inside an indented list item leaves the left margin moved
	r.font("", 9, grey)
	r.f.CellFormat(0, 5, strconv.Itoa(r.f.PageNo()), "", 0, "C", false, 0, "")
}

func (r *renderer) font(style string, size float64, color [3]int) {
	r.f.SetFont("sans", style, size)
	r.f.SetTextColor(color[0], color[1], color[2])
}

func (r *renderer) titlePage() {
	r.f.AddPage()
	r.f.SetY(110)
	r.font("B", 32, black)
	r.f.MultiCell(0, 14, r.p.Title, "", "C", false)
}

// tocEntry is one line of the table of contents.
type tocEntry struct {
	group string // heading above the entry; a new heading starts when it changes
	item  int    // index into links and pages
	note  string // grey text after the title (the artist)
	title string
}

func (r *renderer) toc() {
	var entries []tocEntry
	for i, cs := range r.p.CheatSheets {
		entries = append(entries, tocEntry{group: "Cheat sheets", item: i, title: cs.Title()})
	}
	for i, s := range r.p.Songs {
		e := tocEntry{group: r.tocGroup(s), item: len(r.p.CheatSheets) + i, title: s.Title}
		if r.p.Sort != library.SortArtist {
			e.note = r.p.Artist(s)
		}
		entries = append(entries, e)
	}

	f := r.f
	f.AddPage()
	r.font("B", 20, black)
	f.CellFormat(0, 10, "Contents", "", 1, "L", false, 0, "")
	f.Ln(3)
	pageW, _ := f.GetPageSize()
	width := pageW - marginL - marginR
	group := ""
	for _, e := range entries {
		if e.group != group {
			group = e.group
			if f.GetY() > 250 {
				f.AddPage()
			}
			f.Ln(2)
			r.font("B", 12, black)
			f.CellFormat(0, 7, group, "", 1, "L", false, 0, "")
		}
		num := "0"
		if r.pages != nil {
			num = strconv.Itoa(r.pages[e.item])
		}
		link := r.links[e.item]
		r.font("", 11, black)
		tw := f.GetStringWidth(e.title) + 1
		f.CellFormat(tw, 6, e.title, "", 0, "L", false, link, "")
		used := tw
		if e.note != "" {
			r.font("I", 9, grey)
			aw := f.GetStringWidth(e.note) + 3
			f.CellFormat(aw, 6, "  "+e.note, "", 0, "L", false, link, "")
			used += aw
		}
		r.font("", 11, black)
		nw := f.GetStringWidth("0000")
		rest := width - used - nw
		r.font("", 9, grey)
		dots := ""
		if dw := f.GetStringWidth(" ."); rest > dw {
			dots = strings.Repeat(" .", int((rest-1)/dw))
		}
		f.CellFormat(max(rest, 0), 6, dots, "", 0, "R", false, link, "")
		r.font("", 11, black)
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

func (r *renderer) song(item int, s *song.Song) {
	f := r.f
	r.cur, r.curStart = s, f.PageNo()+1
	r.startItem(item)

	r.font("B", 22, black)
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
			if sec.Fenced {
				r.lyrics(sec.Lines, 10)
			} else {
				r.markdown(sec.Lines, 10)
			}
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
	r.font("", size, black)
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
		r.font("", size, black) // the header of a new page changes the font
		r.f.SetX(x)
		r.f.MultiCell(w, lyricLineH, l, "", "L", false)
	}
}
