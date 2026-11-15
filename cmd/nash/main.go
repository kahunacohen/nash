// Command nash manages Markdown song charts and renders PDF song books.
package main

import (
	"errors"
	"fmt"
	"os"

	"nash/cli"
)

func main() {
	if err := cli.NewRoot().Execute(); err != nil {
		if !errors.Is(err, cli.ErrProblems) {
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		os.Exit(1)
	}
}
