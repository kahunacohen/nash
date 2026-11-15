package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"nash/config"
	"nash/library"
	"nash/song"
)

// taxonomyChoice is how `nash init` decides about creating taxonomy.yaml.
type taxonomyChoice string

const (
	taxonomyAsk taxonomyChoice = "ask"
	taxonomyNo  taxonomyChoice = "no"
	taxonomyYes taxonomyChoice = "yes"
)

func newInitCmd() *cobra.Command {
	var yes, no bool
	cmd := &cobra.Command{
		Use:   "init [dir]",
		Short: "Set the songs folder (keeps the configured one; asks if none), and offer to create taxonomy.yaml",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			in := bufio.NewReader(cmd.InOrStdin())
			abs, err := initDir(cmd, in, args)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(abs, 0o755); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			cfgPath, err := config.Save(config.Config{SongsDir: abs})
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "songs folder: %s (saved in %s)\n", abs, cfgPath)

			choice := taxonomyAsk
			switch {
			case yes:
				choice = taxonomyYes
			case no:
				choice = taxonomyNo
			}
			if err := offerTaxonomy(cmd, in, abs, choice); err != nil {
				return err
			}

			matches, err := filepath.Glob(filepath.Join(abs, "*.md"))
			if err != nil {
				return err
			}
			if len(matches) == 0 {
				p := filepath.Join(abs, "example-song.md")
				content := song.NewFile(song.NewParams{Title: "Example Song", Artist: "Nobody", Key: "G", Tempo: 100, Time: "4/4", Genre: "folk", Feel: []string{"straight"}})
				if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
					return err
				}
				fmt.Fprintf(out, "created %s\n", p)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "taxonomy", false, "create taxonomy.yaml without asking")
	cmd.Flags().BoolVar(&no, "no-taxonomy", false, "do not create taxonomy.yaml")
	cmd.MarkFlagsMutuallyExclusive("taxonomy", "no-taxonomy")
	return cmd
}

// initDir picks the songs folder for `nash init`: the argument if given, else the folder already
// in the config (so running init again keeps it), else the folder the user types when asked.
// It never uses the current directory without being told to.
func initDir(cmd *cobra.Command, in *bufio.Reader, args []string) (string, error) {
	if len(args) == 1 {
		return filepath.Abs(expandHome(args[0]))
	}
	c, err := config.Load()
	if err != nil {
		return "", err
	}
	if c.SongsDir != "" {
		return c.SongsDir, nil
	}
	if !isTerminal(os.Stdin) {
		return "", errors.New("no songs folder is configured: run `nash init <folder>`")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	def := filepath.Join(home, "songs")
	fmt.Fprintf(cmd.OutOrStdout(), "Songs folder [%s]: ", def)
	answer, err := in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return def, nil
	}
	return filepath.Abs(expandHome(answer))
}

// expandHome turns a leading "~/" into the home folder. The shell does this for arguments,
// but not for text typed at a prompt.
func expandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(home, strings.TrimPrefix(p, "~"))
}

// offerTaxonomy creates <dir>/taxonomy.yaml with the default lists, after asking when choice
// is taxonomyAsk. An existing file is never changed. When stdin is not a terminal, the
// question is not asked and the answer is the default (yes).
func offerTaxonomy(cmd *cobra.Command, in *bufio.Reader, dir string, choice taxonomyChoice) error {
	out := cmd.OutOrStdout()
	path := filepath.Join(dir, library.TaxonomyFile)
	if _, err := os.Stat(path); err == nil {
		fmt.Fprintf(out, "%s already exists; not changed\n", path)
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if choice == taxonomyAsk {
		choice = taxonomyYes
		if isTerminal(os.Stdin) {
			fmt.Fprintf(out, "Create %s with the default genres and feels?\n", library.TaxonomyFile)
			fmt.Fprint(out, "With it, genre and feel must come from its lists. Without it, they are free text. [Y/n] ")
			answer, err := in.ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			if a := strings.ToLower(strings.TrimSpace(answer)); a == "n" || a == "no" {
				choice = taxonomyNo
			}
		}
	}
	if choice == taxonomyNo {
		fmt.Fprintf(out, "no %s: genre and feel are free text (run `nash init --taxonomy` to create it later)\n", library.TaxonomyFile)
		return nil
	}
	if err := os.WriteFile(path, []byte(library.TaxonomyYAML(song.DefaultTaxonomy())), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, "created %s (edit it to change the lists)\n", path)
	return nil
}

func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
