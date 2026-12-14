package stats

// Fit is a least-squares straight line y = Intercept + Slope·x.
type Fit struct {
	Slope     float64 `json:"slope"`
	Intercept float64 `json:"intercept"`
	// R2 is the share of the variance in y the line explains (0 to 1).
	R2 float64 `json:"r2"`
}

// LinearFit fits a line through the points (x[i], y[i]). With fewer than two
// points, or all x equal, it returns a flat line through the mean.
func LinearFit(x, y []float64) Fit {
	n := min(len(x), len(y))
	if n == 0 {
		return Fit{}
	}
	var sx, sy float64
	for i := range n {
		sx += x[i]
		sy += y[i]
	}
	mx, my := sx/float64(n), sy/float64(n)
	var sxx, sxy, syy float64
	for i := range n {
		dx, dy := x[i]-mx, y[i]-my
		sxx += dx * dx
		sxy += dx * dy
		syy += dy * dy
	}
	if sxx == 0 {
		return Fit{Intercept: my}
	}
	slope := sxy / sxx
	f := Fit{Slope: slope, Intercept: my - slope*mx}
	if syy > 0 {
		f.R2 = (sxy * sxy) / (sxx * syy)
	}
	return f
}
