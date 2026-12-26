package elo

import (
	"math"
	"math/rand"
	"testing"
)

func TestPairsEstimate(t *testing.T) {
	if diff, _ := (Pairs{10, 20, 40, 20, 10}).Estimate(); math.Abs(diff) > 1e-9 {
		t.Fatalf("an even result is %v Elo, want 0", diff)
	}

	// 0.75 per game is 190.8 Elo.
	if diff, margin := (Pairs{0, 0, 50, 0, 50}).Estimate(); math.Abs(diff-190.85) > 0.1 || margin <= 0 {
		t.Fatalf("got %v +/- %v", diff, margin)
	}

	if _, margin := (Pairs{}).Estimate(); !math.IsInf(margin, 1) {
		t.Fatal("no games means no information")
	}
}

func TestLLRSignAndSymmetry(t *testing.T) {
	good, bad := Pairs{5, 10, 40, 30, 15}, Pairs{15, 30, 40, 10, 5}

	if a, b := good.LLR(-5, 5), bad.LLR(-5, 5); a <= 0 || math.Abs(a+b) > 1e-9 {
		t.Fatalf("mirrored results must give opposite ratios, got %v and %v", a, b)
	}

	if (Pairs{}).LLR(0, 5) != 0 || (Pairs{0, 0, 7, 0, 0}).LLR(0, 5) != 0 {
		t.Fatal("no spread means no evidence yet")
	}
}

// Runs whole simulated tests and checks that wrong verdicts are rare.
func TestSPRTErrorRates(t *testing.T) {
	rng := rand.New(rand.NewSource(3))

	accepted := func(trueElo float64) float64 {
		p := 1 / (1 + math.Pow(10, -trueElo/400))
		yes := 0

		const runs = 300
		for i := 0; i < runs; i++ {
			var pairs Pairs

			for {
				points := 2
				for g := 0; g < 2; g++ {
					// Half the games are draws.
					if x := rng.Float64(); x < p-0.25 {
						points++
					} else if x > p+0.25 {
						points--
					}
				}
				pairs[points]++

				if llr := pairs.LLR(0, 20); pairs.Total() > 20 && math.Abs(llr) >= SPRTBound {
					if llr > 0 {
						yes++
					}

					break
				}
			}
		}

		return float64(yes) / runs
	}

	if got := accepted(0); got > 0.10 {
		t.Fatalf("a change worth nothing was accepted %.0f%% of the time", 100*got)
	}

	if got := accepted(20); got < 0.90 {
		t.Fatalf("a real gain was accepted only %.0f%% of the time", 100*got)
	}
}
