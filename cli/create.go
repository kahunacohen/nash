package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"nash/config"
	"nash/library"
	"nash/song"
)

func newCreateCmd(rf *rootFlags) *cobra.Command {
	var p song.NewParams
	var force bool
	cmd := &cobra.Command{
		Use:   `create "Title"`,
		Short: "Create a new song file from the template",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p.Title = args[0]
			dir, err := config.SongsDir(rf.dir)
			if err != nil {
				return err
			}
			tax, err := library.LoadTaxonomy(dir)
			if err != nil {
				return err
			}
			out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
			if canon, alias := tax.CanonicalArtist(p.Artist); alias {
				fmt.Fprintf(out, "note: artist %q is an alias; using %q\n", p.Artist, canon)
				p.Artist = canon
			}

			slug := song.Slug(p.Title)
			if slug == "" {
				return fmt.Errorf("title %q has no letters or digits to make a file name", p.Title)
			}
			path := filepath.Join(dir, slug+".md")
			content := song.NewFile(p)

			// Check the values with the same rules as `nash validate`.
			s, probs := song.Parse(path, []byte(content))
			if s != nil {
				probs = append(probs, song.Validate(s, tax)...)
			}
			bad := false
			for _, pr := range probs {
				if pr.Severity == song.SeverityError {
					fmt.Fprintf(errOut, "error: %s\n", pr.Message)
					bad = true
				}
			}
			if bad {
				return ErrProblems
			}

			if _, err := os.Stat(path); err == nil && !force {
				return fmt.Errorf("%s already exists (use --force to overwrite)", path)
			} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				return err
			}
			fmt.Fprintln(out, path)
			return nil
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&p.Artist, "artist", "", "artist")
	fl.StringVar(&p.Key, "key", "", "key, e.g. Bm, F#, Eb")
	fl.IntVar(&p.Tempo, "tempo", 0, "tempo in BPM")
	fl.StringVar(&p.Time, "time", "", "time signature, e.g. 4/4")
	fl.StringVar(&p.Genre, "genre", "", "genre (from taxonomy.yaml)")
	fl.StringSliceVar(&p.Feel, "feel", nil, "feel (from taxonomy.yaml); repeat or comma-separate for more")
	fl.StringSliceVar(&p.Tags, "tag", nil, "tag; repeat or comma-separate for more")
	fl.BoolVar(&force, "force", false, "overwrite an existing file")
	return cmd
}
