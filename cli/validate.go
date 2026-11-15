package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"nash/library"
	"nash/song"
)

func newValidateCmd(rf *rootFlags) *cobra.Command {
	var fix bool
	cmd := &cobra.Command{
		Use:   "validate [files...]",
		Short: "Check song files; exit code 1 if any has an error",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			probs, err := collectProblems(rf, args)
			if err != nil {
				return err
			}
			if fix {
				changed, err := applyFixes(out, probs)
				if err != nil {
					return err
				}
				if changed {
					if probs, err = collectProblems(rf, args); err != nil {
						return err
					}
				}
			}
			return printProblems(out, probs)
		},
	}
	cmd.Flags().BoolVar(&fix, "fix", false, "rewrite safe problems: artist alias, key/genre/feel spelling")
	return cmd
}

// collectProblems loads the library (for cross-file checks) and returns the problems of the
// given files, or of all files when none are given.
func collectProblems(rf *rootFlags, files []string) ([]song.Problem, error) {
	lib, libErr := loadLibrary(rf)
	if len(files) == 0 {
		if libErr != nil {
			return nil, libErr
		}
		probs := append([]song.Problem{}, lib.Problems...)
		for _, e := range lib.Entries {
			probs = append(probs, e.Problems...)
		}
		return probs, nil
	}

	var probs []song.Problem
	var tax *song.Taxonomy
	byPath := map[string]*library.Entry{}
	if libErr == nil {
		tax = lib.Taxonomy
		for _, e := range lib.Entries {
			byPath[e.Path] = e
		}
	}
	for _, f := range files {
		abs, err := filepath.Abs(f)
		if err != nil {
			return nil, err
		}
		if e, ok := byPath[abs]; ok {
			probs = append(probs, e.Problems...)
			continue
		}
		e, err := library.LoadFile(abs, tax)
		if err != nil {
			return nil, err
		}
		probs = append(probs, e.Problems...)
	}
	return probs, nil
}

func printProblems(out io.Writer, probs []song.Problem) error {
	sort.SliceStable(probs, func(i, j int) bool {
		if probs[i].File != probs[j].File {
			return probs[i].File < probs[j].File
		}
		return probs[i].Line < probs[j].Line
	})
	errs, warns := 0, 0
	cwd, _ := os.Getwd()
	for _, p := range probs {
		p.File = rel(cwd, p.File)
		fmt.Fprintln(out, p.String())
		if p.Severity == song.SeverityError {
			errs++
		} else {
			warns++
		}
	}
	fmt.Fprintf(out, "%d error(s), %d warning(s)\n", errs, warns)
	if errs > 0 {
		return ErrProblems
	}
	return nil
}

// applyFixes rewrites the fixable problems in place. Each fix replaces Old with New on its line,
// searching from its column, so only the front-matter value changes.
func applyFixes(out io.Writer, probs []song.Problem) (bool, error) {
	byFile := map[string][]*song.Fix{}
	for _, p := range probs {
		if p.Fix != nil {
			byFile[p.File] = append(byFile[p.File], p.Fix)
		}
	}
	changed := false
	cwd, _ := os.Getwd()
	for file, fixes := range byFile {
		data, err := os.ReadFile(file)
		if err != nil {
			return changed, err
		}
		lines := strings.Split(string(data), "\n")
		n := 0
		for _, fx := range fixes {
			if fx.Line < 1 || fx.Line > len(lines) {
				continue
			}
			runes := []rune(lines[fx.Line-1])
			start := min(max(fx.Col-1, 0), len(runes))
			head, tail := string(runes[:start]), string(runes[start:])
			idx := strings.Index(tail, fx.Old)
			if idx < 0 {
				fmt.Fprintf(out, "could not fix %s:%d: %q not found\n", rel(cwd, file), fx.Line, fx.Old)
				continue
			}
			lines[fx.Line-1] = head + tail[:idx] + fx.New + tail[idx+len(fx.Old):]
			fmt.Fprintf(out, "fixed %s:%d: %q → %q\n", rel(cwd, file), fx.Line, fx.Old, fx.New)
			n++
		}
		if n > 0 {
			if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
				return changed, err
			}
			changed = true
		}
	}
	return changed, nil
}
