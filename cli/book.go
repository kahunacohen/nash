package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"nash/library"
	"nash/pdf"
)

func newBookCmd(rf *rootFlags) *cobra.Command {
	ff := &filterFlags{}
	var output, title string
	var noTOC bool
	cmd := &cobra.Command{
		Use:   "book [text]",
		Short: "Render the matching songs (all by default) to one PDF song book",
		RunE: func(cmd *cobra.Command, args []string) error {
			by := library.SortBy(ff.sort)
			if by != library.SortTitle && by != library.SortArtist {
				return fmt.Errorf("book --sort must be title or artist, got %q", ff.sort)
			}
			text := strings.Join(args, " ")
			lib, songs, err := selectSongs(cmd, rf, ff, text)
			if err != nil {
				return err
			}
			if len(songs) == 0 {
				return errors.New("no songs match: nothing to render")
			}
			err = pdf.Render(pdf.BookParams{
				Artist: lib.Canonical,
				Output: output,
				Songs:  songs,
				Sort:   by,
				TOC:    !noTOC,
				Title:  title,
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s (%d song(s))\n", output, len(songs))
			return nil
		},
	}
	ff.register(cmd, "order: title or artist")
	cmd.Flags().StringVarP(&output, "output", "o", "songbook.pdf", "PDF file to write")
	cmd.Flags().StringVar(&title, "book-title", "Song Book", "title on the title page")
	cmd.Flags().BoolVar(&noTOC, "no-toc", false, "leave out the title page and table of contents")
	return cmd
}
