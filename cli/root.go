// Package cli holds the cobra commands of nash.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"nash/config"
	"nash/library"
	"nash/song"
)

// ErrProblems means a command already printed its problems; main exits with code 1.
var ErrProblems = errors.New("problems found")

type rootFlags struct {
	dir string
}

// NewRoot builds the nash command tree.
func NewRoot() *cobra.Command {
	rf := &rootFlags{}
	root := &cobra.Command{
		Use:           "nash",
		Short:         "Keep song charts in Markdown and render them as a PDF song book",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&rf.dir, "dir", "", "songs folder (overrides NASH_DIR and the config file)")
	root.AddCommand(
		newInitCmd(),
		newCreateCmd(rf),
		newValidateCmd(rf),
		newListCmd(rf),
		newFindCmd(rf),
		newBookCmd(rf),
	)
	return root
}

// loadLibrary resolves the songs folder and loads it.
func loadLibrary(rf *rootFlags) (*library.Library, error) {
	dir, err := config.SongsDir(rf.dir)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("songs folder %s does not exist: run `nash init %s` or fix --dir / NASH_DIR", dir, dir)
	}
	return library.Load(dir)
}

// reportSkipped prints one line for each file that has errors and is left out of the output.
func reportSkipped(w io.Writer, lib *library.Library) {
	for _, e := range lib.Entries {
		if e.HasErrors() {
			n := 0
			for _, p := range e.Problems {
				if p.Severity == song.SeverityError {
					n++
				}
			}
			fmt.Fprintf(w, "skipped %s: %d error(s); run `nash validate` for details\n", rel(lib.Dir, e.Path), max(n, 1))
		}
	}
}

// rel returns path relative to dir when possible, for shorter output.
func rel(dir, path string) string {
	if r, err := filepath.Rel(dir, path); err == nil && !filepath.IsAbs(r) && r != "" && r[0] != '.' {
		return r
	}
	return path
}
