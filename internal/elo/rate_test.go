package elo

import (
	"math"
	"math/rand"
	"testing"
)

func TestRateAgainstOneOpponent(t *testing.T) {
	// 27% against 2700 is 172.8 Elo below it.
	rating, margin := Rate([]Opponent{{Rating: 2700, Wins: 80, Draws: 56, Losses: 264}})

	if math.Abs(rating-2527.2) > 0.5 || margin < 20 || margin > 45 {
		t.Fatalf("got %.1f +/- %.1f", rating, margin)
	}

	if rating, _ := Rate([]Opponent{{Rating: 2600, Wins: 10, Draws: 5, Losses: 10}}); math.Abs(rating-2600) > 1e-6 {
		t.Fatalf("an even score means an equal rating, got %v", rating)
	}
}

func TestRateWithoutWinsOrLosses(t *testing.T) {
	if r, m := Rate([]Opponent{{Rating: 2600, Wins: 5}}); !math.IsInf(r, 1) || !math.IsInf(m, 1) {
		t.Fatalf("only wins: got %v +/- %v", r, m)
	}

	if r, m := Rate([]Opponent{{Rating: 2600, Losses: 5}}); !math.IsInf(r, -1) || !math.IsInf(m, 1) {
		t.Fatalf("only losses: got %v +/- %v", r, m)
	}

	if _, m := Rate(nil); !math.IsInf(m, 1) {
		t.Fatal("no games means no information")
	}
}

// Simulates whole tournaments: the true rating must fall inside the margin about
// 95% of the time.
func TestRateMarginCoversTheTruth(t *testing.T) {
	rng := rand.New(rand.NewSource(5))

	const runs, truth = 1000, 2790.0

	inside := 0

	for i := 0; i < runs; i++ {
		var opponents []Opponent

		for level := 2500.0; level <= 3000; level += 100 {
			o := Opponent{Rating: level}
			p := 1 / (1 + math.Pow(10, (level-truth)/400))
			draw := math.Min(p, 1-p) / 2

			for g := 0; g < 144; g++ {
				switch x := rng.Float64(); {
				case x < p-draw/2:
					o.Wins++
				case x < p+draw/2:
					o.Draws++
				default:
					o.Losses++
				}
			}

			opponents = append(opponents, o)
		}

		if rating, margin := Rate(opponents); math.Abs(rating-truth) <= margin {
			inside++
		}
	}

	if share := float64(inside) / runs; share < 0.92 || share > 0.98 {
		t.Fatalf("the margin held the true rating in %.1f%% of tournaments, want about 95%%", 100*share)
	}
}
