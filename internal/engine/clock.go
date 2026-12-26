package engine

import (
	"time"

	"vajra/internal/chess"
)

// SoftLimit is the time a normal move should take. The time limit of the search
// is then only the most it may use. It applies to the next search and is reset
// after it, like NodeLimit. Zero means the time limit is all there is.
var SoftLimit time.Duration

// timer decides after each finished iteration whether to start another one.
type timer struct {
	start       time.Time
	soft, limit time.Duration

	best   chess.Move
	score  int
	stable int // iterations in a row with the same best move
	drop   int // how far the score fell in the last iteration
	depth  int
}

func (t *timer) finished(best chess.Move, score int) {
	if t.depth > 0 {
		t.drop = max(t.score-score, 0)

		if sameMove(best, t.best) {
			t.stable++
		} else {
			t.stable = 0
		}
	}

	t.best, t.score = best, score
	t.depth++
}

func (t *timer) enough() bool {
	if t.limit <= 0 || t.depth == 0 {
		return false
	}

	elapsed := time.Since(t.start)

	if t.soft <= 0 {
		return elapsed >= t.limit*2/3
	}

	return elapsed >= t.target()
}

// target is the time after which no new iteration starts: more than usual while
// the best move keeps changing or the score falls, less once it has settled. An
// iteration takes longer than all before it, so this stays below the soft limit.
func (t *timer) target() time.Duration {
	percent := 100 - 10*min(t.stable, 6)
	percent += percent * min(t.drop, 60) / 60

	return min(t.soft*time.Duration(percent)/100, t.limit)
}
