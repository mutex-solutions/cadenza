package stats

import (
	"math"
	"testing"
	"time"
)

func near(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func TestQuantileInterpolates(t *testing.T) {
	s := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	cases := []struct{ q, want float64 }{{0, 1}, {0.5, 5.5}, {0.95, 9.55}, {0.99, 9.91}, {1, 10}, {-1, 1}, {2, 10}}
	for _, c := range cases {
		if got := Quantile(s, c.q); !near(got, c.want, 1e-9) {
			t.Errorf("Quantile(%v) = %v, want %v", c.q, got, c.want)
		}
	}
	if !math.IsNaN(Quantile(nil, 0.5)) {
		t.Error("empty quantile should be NaN")
	}
	if got := Quantile([]float64{7}, 0.99); got != 7 {
		t.Errorf("single value quantile %v", got)
	}
}

func TestSummarize(t *testing.T) {
	var d []time.Duration
	for i := 1; i <= 100; i++ {
		d = append(d, time.Duration(101-i)*time.Millisecond) // unsorted on purpose
	}
	s := Summarize(d)
	if s.N != 100 || !near(s.P50, 50.5, 1e-9) || !near(s.P95, 95.05, 1e-9) || !near(s.P99, 99.01, 1e-9) || s.Max != 100 || !near(s.Mean, 50.5, 1e-9) {
		t.Fatalf("summary %+v", s)
	}
	if (Summarize(nil) != Summary{}) {
		t.Fatal("empty summary should be zero")
	}
}

func TestMedian(t *testing.T) {
	if Median([]float64{3, 1, 2}) != 2 || Median([]float64{4, 1, 3, 2}) != 2.5 {
		t.Fatal("median wrong")
	}
}

func TestMannWhitneyExactMatchesTables(t *testing.T) {
	// Complete separation of 5 against 5: the smallest one-sided p, 1/252.
	base := []float64{10, 11, 12, 13, 14}
	head := []float64{20, 21, 22, 23, 24}
	if p := MannWhitneyGreater(base, head); !near(p, 1.0/252, 1e-12) {
		t.Fatalf("separated p = %v", p)
	}
	// The other direction: certainly not greater.
	if p := MannWhitneyGreater(head, base); p != 1 {
		t.Fatalf("reversed p = %v", p)
	}
	// Head ranks 4, 7, 8, 9, 10 (sum 38). Subsets of five ranks summing to at
	// least 38: {6..10}, {5,7,8,9,10}, {4,7,8,9,10}, {5,6,8,9,10}, so 4/252.
	head2 := []float64{13.5, 21, 22, 23, 24}
	base2 := []float64{10, 11, 12, 14, 20}
	if p := MannWhitneyGreater(base2, head2); !near(p, 4.0/252, 1e-12) {
		t.Fatalf("one swap p = %v", p)
	}
}

func TestMannWhitneyIdenticalSamplesAreNotSignificant(t *testing.T) {
	x := []float64{5, 5, 5, 5, 5}
	if p := MannWhitneyGreater(x, x); p < 0.5 {
		t.Fatalf("all ties gave p = %v", p)
	}
	if p := MannWhitneyGreater(nil, x); p != 1 {
		t.Fatalf("empty gave %v", p)
	}
}

func TestMannWhitneyTiesUseMidRanks(t *testing.T) {
	r := doubledMidRanks([]float64{1, 2, 2}, []float64{2, 3})
	want := []int{2, 6, 6, 6, 10} // ranks 1, 3, 3, 3, 5 doubled
	for i := range want {
		if r[i] != want[i] {
			t.Fatalf("ranks %v, want %v", r, want)
		}
	}
}

func TestMannWhitneyNormalApproximationAgreesWithExact(t *testing.T) {
	var x, y []float64
	for i := range 35 {
		x = append(x, float64(i))
		y = append(y, float64(i)+6.5)
	}
	ranks := doubledMidRanks(x, y)
	obs := 0
	for _, r := range ranks[len(x):] {
		obs += r
	}
	exact := exactUpperTail(ranks, len(y), obs)
	approx := MannWhitneyGreater(x, y) // 70 values: the normal path
	if !near(exact, approx, 0.01) {
		t.Fatalf("exact %v vs normal %v", exact, approx)
	}
	if approx > 0.05 {
		t.Fatalf("a clear shift should be significant, p = %v", approx)
	}
}

func TestLinearFit(t *testing.T) {
	x := []float64{0, 1, 2, 3, 4}
	y := []float64{1, 3, 5, 7, 9}
	f := LinearFit(x, y)
	if !near(f.Slope, 2, 1e-12) || !near(f.Intercept, 1, 1e-12) || !near(f.R2, 1, 1e-12) {
		t.Fatalf("fit %+v", f)
	}
	flat := LinearFit([]float64{1, 1, 1}, []float64{2, 4, 6})
	if flat.Slope != 0 || flat.Intercept != 4 {
		t.Fatalf("vertical points: %+v", flat)
	}
	if (LinearFit(nil, nil) != Fit{}) {
		t.Fatal("empty fit")
	}
	noisy := LinearFit([]float64{0, 1, 2, 3}, []float64{5, 5, 5, 5})
	if noisy.Slope != 0 || noisy.R2 != 0 {
		t.Fatalf("flat data: %+v", noisy)
	}
}
