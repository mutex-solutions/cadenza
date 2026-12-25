package main

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// report collects what the rehearsal finds and prints it as Markdown.
type report struct {
	mu       sync.Mutex
	text     strings.Builder
	problems []string
	seen     map[string]int
	progress io.Writer
	started  time.Time
}

func newReport(progress io.Writer) *report {
	return &report{seen: map[string]int{}, progress: progress, started: time.Now()}
}

// section starts a part of the report.
func (r *report) section(format string, args ...any) {
	title := fmt.Sprintf(format, args...)
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Fprintf(&r.text, "\n## %s\n\n", title)
	fmt.Fprintf(r.progress, "[%4.0fs] %s\n", time.Since(r.started).Seconds(), title)
}

// say adds a line that is no problem.
func (r *report) say(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Fprintf(&r.text, "- %s\n", line)
	fmt.Fprintf(r.progress, "         %s\n", line)
}

// problem adds something the upgrade must not do, or a step that failed.
// The same one again is counted and not repeated.
func (r *report) problem(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen[line]++
	if r.seen[line] > 1 {
		return
	}
	r.problems = append(r.problems, line)
	fmt.Fprintf(&r.text, "- **PROBLEM:** %s\n", line)
	fmt.Fprintf(r.progress, "         PROBLEM: %s\n", line)
}

// check says what, as a problem when it is not so.
func (r *report) check(ok bool, format string, args ...any) {
	if ok {
		r.say("ok: "+format, args...)
		return
	}
	r.problem(format, args...)
}

// failed reports an error and says if there was one.
func (r *report) failed(err error, doing string) bool {
	if err != nil {
		r.problem("%s: %v", doing, err)
	}
	return err != nil
}

// differences reports what is not as before: new fields and what a rule
// expects as they are, everything else as a problem.
func (r *report) differences(d differences, rules []rule) {
	expected, open := d.sort(rules)
	for _, g := range open {
		if g.kind != newField {
			r.problem("%s", g)
		}
	}
	for _, g := range expected {
		r.say("expected: %s. Why: %s", g, g.why)
	}
	for _, g := range open {
		if g.kind == newField {
			r.say("%s", g)
		}
	}
	if len(expected)+len(open) == 0 {
		r.say("ok: no difference")
	}
}

// markdown is the whole report, the verdict first.
func (r *report) markdown(title string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	if len(r.problems) == 0 {
		fmt.Fprintf(&b, "**No problem found.** It took %s.\n", time.Since(r.started).Round(time.Second))
	} else {
		fmt.Fprintf(&b, "**%d problems.** It took %s.\n\n", len(r.problems), time.Since(r.started).Round(time.Second))
		for _, p := range r.problems {
			fmt.Fprintf(&b, "1. %s (%d×)\n", p, r.seen[p])
		}
	}
	b.WriteString(r.text.String())
	return b.String()
}
