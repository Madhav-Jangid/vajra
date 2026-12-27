package tune

import (
	"fmt"
	"math"
	"runtime"
	"sync"

	"vajra/internal/engine"
)

// FitOptions are the settings of Fit.
type FitOptions struct {
	Epochs int
	Rate   float64 // first step size in centipawns; it falls to a hundredth
	Blend  float64 // how much the game result counts, the rest being the search score
	Pull   float64 // holds weights near their start when few positions use them
	Smooth float64 // holds neighbouring steps of a mobility table together, likewise
	Log    func(format string, args ...any)
}

// Errors are mean squared errors of the predicted result.
type Errors struct {
	Train, Check float64
}

// Report says what Fit did.
type Report struct {
	Positions, Held int
	Scale           float64 // turns centipawns into a winning chance
	Before, After   Errors
}

type values [engine.NumWeights][2]float64

// One block of positions in twenty is held back to check the result. Blocks, because
// positions of one game follow each other.
const (
	blockSize  = 100
	checkEvery = 20
	spanSize   = 2000 // positions a worker takes at once
)

func held(i int) bool { return i/blockSize%checkEvery == 5 }

func sigmoid(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

func (d *Data) eval(i int, w *values) float64 {
	var mg, eg float64

	for _, e := range d.of(i) {
		mg += float64(e.count) * w[e.weight][0]
		eg += float64(e.count) * w[e.weight][1]
	}

	return float64(d.offset[i]) + mg*float64(d.mg[i]) + eg*float64(d.eg[i])
}

// span is a run of positions of one part that a worker handles.
type span struct {
	data     *Data
	from, to int
}

type sums struct {
	train, check   float64
	trained, heldN int
	grad           values
}

// pass goes over all positions in parallel. A blend of 1 aims at the game results, 0
// at the search scores. The gradient is that of the mean error over the training positions.
func pass(spans []span, w *values, scale, blend float64, gradient bool) sums {
	results := make([]sums, runtime.NumCPU())
	work := make(chan span)

	var wg sync.WaitGroup

	for n := range results {
		wg.Add(1)

		go func(r *sums) {
			defer wg.Done()

			for s := range work {
				d := s.data

				for i := s.from; i < s.to; i++ {
					p := sigmoid(scale * d.eval(i, w))
					target := blend*float64(d.result[i]) + (1-blend)*sigmoid(scale*float64(d.score[i]))
					diff := p - target

					if held(i) {
						r.check += diff * diff
						r.heldN++

						continue
					}

					r.train += diff * diff
					r.trained++

					if !gradient {
						continue
					}

					slope := 2 * diff * p * (1 - p) * scale
					mg, eg := slope*float64(d.mg[i]), slope*float64(d.eg[i])

					for _, e := range d.of(i) {
						r.grad[e.weight][0] += mg * float64(e.count)
						r.grad[e.weight][1] += eg * float64(e.count)
					}
				}
			}
		}(&results[n])
	}

	for _, s := range spans {
		work <- s
	}

	close(work)
	wg.Wait()

	total := &results[0]

	for i := range results[1:] {
		r := &results[i+1]
		total.train += r.train
		total.check += r.check
		total.trained += r.trained
		total.heldN += r.heldN

		for j := range r.grad {
			total.grad[j][0] += r.grad[j][0]
			total.grad[j][1] += r.grad[j][1]
		}
	}

	n := float64(max(total.trained, 1))
	total.train /= n
	total.check /= float64(max(total.heldN, 1))

	for j := range total.grad {
		total.grad[j][0] /= n
		total.grad[j][1] /= n
	}

	return *total
}

// findScale finds how centipawns translate into results with the weights as they
// are. It stays fixed afterwards, so that a pawn keeps its worth for the search.
func findScale(spans []span, w *values) float64 {
	low, high := 0.0005, 0.03

	for i := 0; i < 25; i++ {
		a, b := low+(high-low)/3, high-(high-low)/3

		if pass(spans, w, a, 1, false).train < pass(spans, w, b, 1, false).train {
			high = b
		} else {
			low = a
		}
	}

	return (low + high) / 2
}

// Fit adjusts the weights so that the evaluation predicts the results of the games.
func Fit(parts []*Data, start [engine.NumWeights][2]int, opt FitOptions) ([engine.NumWeights][2]int, Report, error) {
	var spans []span

	for _, d := range parts {
		for from := 0; from < d.Len(); from += spanSize {
			spans = append(spans, span{d, from, min(from+spanSize, d.Len())})
		}
	}

	var w, first, mean, square values

	for i := range start {
		first[i] = [2]float64{float64(start[i][0]), float64(start[i][1])}
	}

	w = first
	scale := findScale(spans, &w)
	before := pass(spans, &w, scale, opt.Blend, false)
	report := Report{
		Positions: before.trained,
		Held:      before.heldN,
		Scale:     scale,
		Before:    Errors{before.train, before.check},
	}

	if before.trained == 0 || before.heldN == 0 {
		return start, report, fmt.Errorf("%d positions to learn from and %d to check with are not enough", before.trained, before.heldN)
	}

	const decay1, decay2 = 0.9, 0.999

	for epoch := 1; epoch <= opt.Epochs; epoch++ {
		now := pass(spans, &w, scale, opt.Blend, true)

		if opt.Log != nil && (epoch == 1 || epoch%50 == 0) {
			opt.Log("epoch %4d  error %.6f  held back %.6f\n", epoch, now.train, now.check)
		}

		rate := opt.Rate * math.Pow(0.01, float64(epoch)/float64(opt.Epochs))
		fix1 := 1 - math.Pow(decay1, float64(epoch))
		fix2 := 1 - math.Pow(decay2, float64(epoch))

		old := w

		for i := range w {
			for side := range w[i] {
				if side == 1 && engine.MiddlegameOnly(i) {
					continue
				}

				g := now.grad[i][side] + 2*opt.Pull*(w[i][side]-first[i][side])

				if engine.FollowsOn(i) {
					g += 2 * opt.Smooth * (old[i][side] - old[i-1][side])
				}

				if i+1 < len(w) && engine.FollowsOn(i+1) {
					g += 2 * opt.Smooth * (old[i][side] - old[i+1][side])
				}

				mean[i][side] = decay1*mean[i][side] + (1-decay1)*g
				square[i][side] = decay2*square[i][side] + (1-decay2)*g*g

				if square[i][side] > 0 {
					w[i][side] -= rate * mean[i][side] / fix1 / math.Sqrt(square[i][side]/fix2)
				}
			}
		}
	}

	var out [engine.NumWeights][2]int

	for i := range w {
		for side := range w[i] {
			out[i][side] = int(math.Round(w[i][side]))
			w[i][side] = float64(out[i][side])
		}
	}

	after := pass(spans, &w, scale, opt.Blend, false)
	report.After = Errors{after.train, after.check}

	return out, report, nil
}
