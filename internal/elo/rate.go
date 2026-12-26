package elo

import "math"

// Opponent is a set of games against one opponent of known rating.
type Opponent struct {
	Rating              float64
	Wins, Draws, Losses int
}

// Games is the number of games played against the opponent.
func (o Opponent) Games() int { return o.Wins + o.Draws + o.Losses }

// Rate returns the rating that best explains the results against all opponents
// together, and its 95% margin. The margin covers luck only, not errors in the
// opponents' own ratings. Without both points won and points lost the rating is
// unbounded, and the margin is infinite.
func Rate(opponents []Opponent) (rating, margin float64) {
	var points, games, variance float64

	low, high := math.Inf(1), math.Inf(-1)

	for _, o := range opponents {
		if o.Games() == 0 {
			continue
		}

		n := float64(o.Games())
		score := Score(o.Wins, o.Draws, o.Losses)

		points += score * n
		games += n
		variance += float64(o.Wins)*math.Pow(1-score, 2) + float64(o.Draws)*math.Pow(0.5-score, 2) + float64(o.Losses)*score*score

		low, high = math.Min(low, o.Rating), math.Max(high, o.Rating)
	}

	switch {
	case games == 0:
		return 0, math.Inf(1)
	case points == 0:
		return math.Inf(-1), math.Inf(1)
	case points == games:
		return math.Inf(1), math.Inf(1)
	}

	// The expected score rises with the rating, so halve the interval.
	low, high = low-4000, high+4000

	for i := 0; i < 100; i++ {
		rating = (low + high) / 2

		if expected, _ := expectedPoints(opponents, rating); expected < points {
			low = rating
		} else {
			high = rating
		}
	}

	_, slope := expectedPoints(opponents, rating)

	return rating, confidenceZ * math.Sqrt(variance) / slope
}

// expectedPoints returns the points a player of this rating should score and how
// fast that number grows with the rating.
func expectedPoints(opponents []Opponent, rating float64) (points, slope float64) {
	for _, o := range opponents {
		n := float64(o.Games())
		p := 1 / (1 + math.Pow(10, (o.Rating-rating)/400))

		points += n * p
		slope += n * p * (1 - p) * math.Ln10 / 400
	}

	return points, slope
}
