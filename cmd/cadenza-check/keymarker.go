package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/keymarker"
)

// runKeyMarker looks for a made-up key below the given paths. The key comes
// from a file, so that it is in no command line. What it says never has the
// key in it.
func runKeyMarker(args []string, stdout io.Writer) error {
	f := flag.NewFlagSet("key-marker", flag.ContinueOnError)
	from := f.String("key", "", "file with the made-up key")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *from == "" || f.NArg() == 0 {
		return errors.New("key-marker needs -key file and what to look through")
	}
	key, err := os.ReadFile(*from)
	if err != nil {
		return err
	}
	m, err := keymarker.New(strings.TrimSpace(string(key)))
	if err != nil {
		return err
	}
	total := 0
	for _, root := range f.Args() {
		found, read, err := m.Files(root)
		for _, line := range found {
			fmt.Fprintln(stdout, line)
		}
		total += len(found)
		if err != nil {
			return err
		}
		if read == 0 {
			return fmt.Errorf("%s has no file to read", root)
		}
		fmt.Fprintf(stdout, "%s: %d files read\n", root, read)
	}
	if total > 0 {
		return fmt.Errorf("the key was found %d times", total)
	}
	return nil
}
