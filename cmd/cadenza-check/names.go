package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/filenames"
)

// runNames checks file paths and phone imports on case-insensitive disks.
func runNames(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("names", flag.ContinueOnError)
	if err := fl.Parse(args); err != nil {
		return err
	}
	files, err := listFiles()
	if err != nil {
		return err
	}
	clashes := filenames.Clashes(files)
	for _, c := range clashes {
		qualifier := ""
		if !strings.EqualFold(c[0], c[1]) {
			qualifier = " when imported without extensions"
		}
		fmt.Fprintf(out, "FAIL %s: clashes with %s%s on case-insensitive disks; rename one\n", c[1], c[0], qualifier)
	}
	if len(clashes) > 0 {
		return errChecksFailed
	}
	fmt.Fprintln(out, "names: no file paths or phone imports differ only by capitals")
	return nil
}
