package cli

import (
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"nash/library"
	"nash/song"
)

// filterFlags are the filter options shared by list, find and book.
type filterFlags struct {
	artist string
	feels  []string
	genre  string
	key    string
	lyrics string
	sort   string
	tags   []string
	tempo  string
	title  string
}

func (ff *filterFlags) register(cmd *cobra.Command, sortHelp string) {
	fl := cmd.Flags()
	fl.StringVar(&ff.title, "title", "", "title contains")
	fl.StringVar(&ff.artist, "artist", "", "artist contains (ignores case, \"The\" and punctuation)")
	fl.StringVar(&ff.lyrics, "lyrics", "", "a lyric line contains")
	fl.StringVar(&ff.key, "key", "", "key is exactly, e.g. Bm")
	fl.StringVar(&ff.genre, "genre", "", "genre is exactly")
	fl.StringSliceVar(&ff.feels, "feel", nil, "has this feel (repeat: all must match)")
	fl.StringSliceVar(&ff.tags, "tag", nil, "has this tag (repeat: all must match)")
	fl.StringVar(&ff.tempo, "tempo", "", "tempo, e.g. 90 or 80-100")
	fl.StringVar(&ff.sort, "sort", string(library.SortTitle), sortHelp)
}

func (ff *filterFlags) filter(text string) (library.Filter, error) {
	lo, hi, err := library.ParseTempoRange(ff.tempo)
	if err != nil {
		return library.Filter{}, err
	}
	return library.Filter{
		Artist: ff.artist, Feels: ff.feels, Genre: ff.genre, Key: ff.key, Lyrics: ff.lyrics,
		Tags: ff.tags, TempoMin: lo, TempoMax: hi, Text: text, Title: ff.title,
	}, nil
}

// selectSongs loads the library and returns the matching songs in the requested order.
func selectSongs(cmd *cobra.Command, rf *rootFlags, ff *filterFlags, text string) (*library.Library, []*song.Song, error) {
	by := library.SortBy(ff.sort)
	if !by.Valid() {
		return nil, nil, fmt.Errorf("unknown --sort %q", ff.sort)
	}
	f, err := ff.filter(text)
	if err != nil {
		return nil, nil, err
	}
	lib, err := loadLibrary(rf)
	if err != nil {
		return nil, nil, err
	}
	reportSkipped(cmd.ErrOrStderr(), lib)
	var out []*song.Song
	for _, s := range lib.Songs() {
		if f.Match(s, lib.Canonical(s)) {
			out = append(out, s)
		}
	}
	library.Sort(out, by, lib.Canonical)
	return lib, out, nil
}

func newListCmd(rf *rootFlags) *cobra.Command {
	ff := &filterFlags{}
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List songs (with optional filters)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			lib, songs, err := selectSongs(cmd, rf, ff, "")
			if err != nil {
				return err
			}
			printTable(cmd, lib, songs, "")
			return nil
		},
	}
	ff.register(cmd, "order: title, artist, key or tempo")
	return cmd
}

func newFindCmd(rf *rootFlags) *cobra.Command {
	ff := &filterFlags{}
	var show bool
	cmd := &cobra.Command{
		Use:   "find [text]",
		Short: "Find songs by free text (title, artist, genre, feel, tags, lyrics) and filters",
		RunE: func(cmd *cobra.Command, args []string) error {
			text := strings.Join(args, " ")
			lib, songs, err := selectSongs(cmd, rf, ff, text)
			if err != nil {
				return err
			}
			q := ""
			if show {
				q = text
				if q == "" {
					q = ff.lyrics
				}
			}
			printTable(cmd, lib, songs, q)
			return nil
		},
	}
	ff.register(cmd, "order: title, artist, key or tempo")
	cmd.Flags().BoolVarP(&show, "show-matches", "v", false, "print the lyric lines that match")
	return cmd
}

// printTable prints one row per song. When lyricQuery is set, matching lyric lines follow each row.
func printTable(cmd *cobra.Command, lib *library.Library, songs []*song.Song, lyricQuery string) {
	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "TITLE\tARTIST\tKEY\tTEMPO\tGENRE\tFILE")
	for _, s := range songs {
		tempo := ""
		if s.Tempo > 0 {
			tempo = strconv.Itoa(s.Tempo)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", s.Title, s.Artist, s.Key, tempo, s.Genre, rel(lib.Dir, s.Path))
		if lyricQuery != "" {
			for _, l := range library.MatchingLyrics(s, lyricQuery) {
				fmt.Fprintf(w, "    > %s\n", strings.TrimSpace(l))
			}
		}
	}
	if err := w.Flush(); err != nil {
		fmt.Fprintln(cmd.ErrOrStderr(), err)
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "%d song(s)\n", len(songs))
}
