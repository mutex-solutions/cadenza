package stats

import (
	"math"
	"sort"
)

// exactLimit is the largest pooled sample for which the exact distribution is
// computed; above it the normal approximation is accurate enough.
const exactLimit = 60

// MannWhitneyGreater is the one-sided Mann-Whitney U test (Wilcoxon rank
// sum): the p-value for "values in y tend to be larger than values in x".
// Ties get mid-ranks. Small samples use the exact distribution, so five runs
// against five runs give honest p-values (the smallest possible is 1/252).
// It returns 1 when either sample is empty.
func MannWhitneyGreater(x, y []float64) float64 {
	if len(x) == 0 || len(y) == 0 {
		return 1
	}
	ranks := doubledMidRanks(x, y)
	observed := 0
	for _, r := range ranks[len(x):] {
		observed += r
	}
	if len(ranks) <= exactLimit {
		return exactUpperTail(ranks, len(y), observed)
	}
	return normalUpperTail(ranks, len(x), len(y), observed)
}

// doubledMidRanks ranks x followed by y in one pool and returns twice each
// mid-rank, so tied values keep integer ranks.
func doubledMidRanks(x, y []float64) []int {
	n := len(x) + len(y)
	vals := append(append(make([]float64, 0, n), x...), y...)
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return vals[idx[a]] < vals[idx[b]] })
	ranks := make([]int, n)
	for i := 0; i < n; {
		j := i
		for j+1 < n && vals[idx[j+1]] == vals[idx[i]] {
			j++
		}
		// Ranks i+1..j+1 share their mean; doubled: (i+1)+(j+1).
		for k := i; k <= j; k++ {
			ranks[idx[k]] = i + j + 2
		}
		i = j + 1
	}
	return ranks
}

// exactUpperTail is P(sum of k ranks drawn without replacement ≥ observed),
// counting subsets by dynamic programming over the rank sums.
func exactUpperTail(ranks []int, k, observed int) float64 {
	total := 0
	for _, r := range ranks {
		total += r
	}
	// ways[j][s]: subsets of size j with rank sum s, over the ranks seen so far.
	ways := make([][]float64, k+1)
	for j := range ways {
		ways[j] = make([]float64, total+1)
	}
	ways[0][0] = 1
	for _, r := range ranks {
		for j := k; j >= 1; j-- {
			for s := total; s >= r; s-- {
				ways[j][s] += ways[j-1][s-r]
			}
		}
	}
	var hit, all float64
	for s, w := range ways[k] {
		all += w
		if s >= observed {
			hit += w
		}
	}
	return hit / all
}

// normalUpperTail approximates the upper tail with a normal distribution,
// corrected for ties and for continuity.
func normalUpperTail(ranks []int, n1, n2, observed int) float64 {
	n := float64(n1 + n2)
	// Back to ordinary ranks.
	w := float64(observed) / 2
	mean := float64(n2) * (n + 1) / 2
	counts := map[int]int{}
	for _, r := range ranks {
		counts[r]++
	}
	ties := 0.0
	for _, t := range counts {
		ties += float64(t*t*t - t)
	}
	variance := float64(n1*n2) / 12 * ((n + 1) - ties/(n*(n-1)))
	if variance <= 0 {
		return 1
	}
	z := (w - mean - 0.5) / math.Sqrt(variance)
	return 0.5 * math.Erfc(z/math.Sqrt2)
}
