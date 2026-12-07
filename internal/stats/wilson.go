package stats

import "math"

// z is the standard normal's 97.5th percentile: the two sides of a 95% interval.
const z = 1.959963984540054

// Interval is a range of shares, from low to high, each of 0 to 1.
type Interval struct {
	Low  float64 `json:"low" doc:"The share the range begins at."`
	High float64 `json:"high" doc:"The share the range ends at."`
}

// Wilson is the 95% interval of held over judged, as shares rounded to 4 places. Under no judgement there is
// no interval: it is the zero interval, which nothing serves.
func Wilson(held, judged int) Interval {
	if judged <= 0 {
		return Interval{}
	}
	n, p := float64(judged), float64(held)/float64(judged)
	z2 := z * z
	denominator := 1 + z2/n
	centre := p + z2/(2*n)
	margin := z * math.Sqrt(p*(1-p)/n+z2/(4*n*n))
	return Interval{Low: share((centre - margin) / denominator), High: share((centre + margin) / denominator)}
}

// share clamps a share to 0 to 1 and rounds it to 4 places.
func share(x float64) float64 {
	return math.Round(math.Min(1, math.Max(0, x))*1e4) / 1e4
}
