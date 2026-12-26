package elo

import "math"

// Pairs counts game pairs (one opening, both colours) by the points scored in
// them: 0, 0.5, 1, 1.5 and 2. Counting pairs cancels out the opening's bias.
type Pairs [5]int

// Total is the number of pairs played.
func (p Pairs) Total() int {
	n := 0
	for _, c := range p {
		n += c
	}

	return n
}

// stats returns the mean score per game and the variance of a pair's mean.
func (p Pairs) stats() (mean, variance float64) {
	n := float64(p.Total())

	for i, c := range p {
		mean += float64(c) * float64(i) / 4 / n
	}

	for i, c := range p {
		variance += float64(c) * math.Pow(float64(i)/4-mean, 2) / n
	}

	return mean, variance
}

// Estimate returns the Elo difference and its 95% margin.
func (p Pairs) Estimate() (diff, margin float64) {
	if p.Total() == 0 {
		return 0, math.Inf(1)
	}

	mean, variance := p.stats()
	deviation := confidenceZ * math.Sqrt(variance/float64(p.Total()))

	return Difference(mean), (Difference(math.Min(mean+deviation, 1)) - Difference(math.Max(mean-deviation, 0))) / 2
}

// SPRTBound is the log-likelihood ratio at which a test with 5% error rates
// ends: above it the gain is accepted, below its negative it is rejected.
var SPRTBound = math.Log(0.95 / 0.05)

// LLR is the log-likelihood ratio of a true difference of elo1 over elo0, using
// the normal approximation.
func (p Pairs) LLR(elo0, elo1 float64) float64 {
	if p.Total() == 0 {
		return 0
	}

	mean, variance := p.stats()
	if variance == 0 {
		return 0
	}

	expected := func(e float64) float64 { return 1 / (1 + math.Pow(10, -e/400)) }
	s0, s1 := expected(elo0), expected(elo1)

	return float64(p.Total()) * (s1 - s0) * (2*mean - s0 - s1) / (2 * variance)
}
