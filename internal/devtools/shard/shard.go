// Package shard splits Go packages across CI runners so the race tests
// finish sooner (ADR-0019: parallel and sharded). Packages are balanced by
// how long their tests take, from a weights file kept with the code; a
// package not in the file counts as one second. The command is
// `cadenza-check shard`.
package shard

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// defaultWeight is the weight, in seconds, of a package the weights file
// does not list: most packages test in about a second.
const defaultWeight = 1

// Weights maps a package import path to its test time in seconds.
type Weights map[string]float64

// ParseWeights reads lines of `<import path> <seconds>`; blank lines and
// lines starting with # are skipped.
func ParseWeights(r io.Reader) (Weights, error) {
	w := Weights{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("line %d: want `<import path> <seconds>`, got %q", n, line)
		}
		secs, err := strconv.ParseFloat(fields[1], 64)
		if err != nil || secs <= 0 {
			return nil, fmt.Errorf("line %d: %q is not a positive number of seconds", n, fields[1])
		}
		w[fields[0]] = secs
	}
	return w, sc.Err()
}

// weight is a package's weight.
func (w Weights) weight(pkg string) float64 {
	if s, ok := w[pkg]; ok {
		return s
	}
	return defaultWeight
}

// Split assigns packages to n shards: heaviest first, each to the shard with
// the least weight so far (the lowest-numbered on a tie). The result is the
// same for the same input on every runner, and each shard's packages are
// sorted.
func Split(pkgs []string, w Weights, n int) [][]string {
	if n < 1 {
		n = 1
	}
	order := append([]string(nil), pkgs...)
	sort.SliceStable(order, func(i, j int) bool {
		wi, wj := w.weight(order[i]), w.weight(order[j])
		if wi != wj {
			return wi > wj
		}
		return order[i] < order[j]
	})
	shards := make([][]string, n)
	load := make([]float64, n)
	for _, p := range order {
		lightest := 0
		for i := 1; i < n; i++ {
			if load[i] < load[lightest] {
				lightest = i
			}
		}
		shards[lightest] = append(shards[lightest], p)
		load[lightest] += w.weight(p)
	}
	for _, s := range shards {
		sort.Strings(s)
	}
	return shards
}
