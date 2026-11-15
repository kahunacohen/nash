package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"nash/library"
	"nash/pdf"
)

// defaultBookFile is the file name used when no path, or a folder, is given.
const defaultBookFile = "songbook.pdf"

func newBookCmd(rf *rootFlags) *cobra.Command {
	ff := &filterFlags{}
	var text, title string
	var sheets []string
	var noTOC bool
	cmd := &cobra.Command{
		Use:   "book [path]",
		Short: "Render the matching songs (all by default) to one PDF song book",
		Long: `Render the matching songs (all by default) to one PDF song book.

path is where to write the PDF:
  (none)        ./songbook.pdf
  a folder      <folder>/songbook.pdf
  a file name   that file (.pdf is added if missing)`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			by := library.SortBy(ff.sort)
			if by != library.SortTitle && by != library.SortArtist {
				return fmt.Errorf("book --sort must be title or artist, got %q", ff.sort)
			}
			output, err := bookPath(args)
			if err != nil {
				return err
			}
			cheats, err := pdf.ParseCheatSheets(sheets)
			if err != nil {
				return err
			}
			lib, songs, err := selectSongs(cmd, rf, ff, text)
			if err != nil {
				return err
			}
			if len(songs) == 0 {
				return errors.New("no songs match: nothing to render")
			}
			err = pdf.Render(pdf.BookParams{
				Artist:      lib.Canonical,
				CheatSheets: cheats,
				Output:      output,
				Songs:       songs,
				Sort:        by,
				TOC:         !noTOC,
				Title:       title,
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s (%d song(s))\n", output, len(songs))
			return nil
		},
	}
	ff.register(cmd, "order: title or artist")
	cmd.Flags().StringVar(&text, "text", "", "free text in title, artist, genre, feel, tags or lyrics (as in nash find)")
	cmd.Flags().StringVar(&title, "book-title", "Song Book", "title on the title page")
	cmd.Flags().BoolVar(&noTOC, "no-toc", false, "leave out the table of contents")
	cmd.Flags().StringSliceVar(&sheets, "cheat-sheets", nil, "reference pages before the first song: notation, scales, keys or all (comma-separated)")
	return cmd
}

// bookPath resolves the output argument: none → ./songbook.pdf, an existing folder →
// <folder>/songbook.pdf, anything else → that file, with .pdf added if missing.
// The folder that will hold the file must exist.
func bookPath(args []string) (string, error) {
	if len(args) == 0 {
		return filepath.Abs(defaultBookFile)
	}
	p, err := filepath.Abs(expandHome(args[0]))
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		return filepath.Join(p, defaultBookFile), nil
	}
	if !strings.EqualFold(filepath.Ext(p), ".pdf") {
		p += ".pdf"
	}
	if st, err := os.Stat(filepath.Dir(p)); err != nil || !st.IsDir() {
		return "", fmt.Errorf("folder %s does not exist", filepath.Dir(p))
	}
	return p, nil
}
