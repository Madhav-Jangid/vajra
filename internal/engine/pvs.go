package engine

import (
	"math"
	"time"

	"vajra/internal/chess"
)

var UsePVS = true

var UseLMR = true

const (
	lmrFullMoves = 4

	lmrMinChildDepth = 2
)

func lmrReduction(index, childDepth int, quiet bool) int {
	if !UseLMR || !quiet || index < lmrFullMoves || childDepth < lmrMinChildDepth {
		return 0
	}

	if expLMR {
		r := lmrTable[min(childDepth, 63)][min(index, 63)]

		return min(r, childDepth-1)
	}

	r := 1

	if index >= 2*lmrFullMoves && childDepth >= 4 {
		r = 2
	}

	if index >= 12 && childDepth >= 6 {
		r = 3
	}

	if index >= 20 && childDepth >= 8 {
		r = 4
	}

	return min(r, childDepth-1)
}

// lmrTable holds reductions by child depth and move index.
var lmrTable = func() (t [64][64]int) {
	for depth := 1; depth < 64; depth++ {
		for index := 1; index < 64; index++ {
			t[depth][index] = int(0.75 + math.Log(float64(depth))*math.Log(float64(index))/2.25)
		}
	}

	return t
}()

// noteEval records the static score of a node and reports whether the side to
// move stands better than at its previous turn. In check there is no score, so
// the older one is kept for the comparison two plies later.
func (s *SearchState) noteEval(ply, score int, inCheck bool) bool {
	if ply < 0 || ply >= MaxPly {
		return false
	}

	previous := -Infinity
	if ply >= 2 {
		previous = s.evals[ply-2]
	}

	if inCheck {
		s.evals[ply] = previous

		return false
	}

	s.evals[ply] = score

	return score > previous
}

// givesCheck plays the move to find out, so ask only when it matters.
func givesCheck(p *chess.Position, m chess.Move) bool {
	undo := p.MakeMove(m)
	check := p.InCheck(p.SideToMove)
	p.UnmakeMove(m, undo)

	return check
}

// hopeless reports whether a move near the leaves is so unlikely to raise alpha
// that it need not be searched.
func hopeless(p *chess.Position, m chess.Move, depth, index, staticEval, alpha int, improving bool) bool {
	if !isQuiet(m) {
		return depth <= 5 && m.Flags&chess.Promotion == 0 && mayLose(m) && see(p, m) < -100*depth
	}

	enough := 3 + depth*depth
	if !improving {
		enough /= 2
	}

	return depth <= 4 && index >= enough ||
		depth <= 6 && staticEval+100+90*depth <= alpha ||
		depth <= 6 && exchange(p, m) < -50*depth
}

func searchMove(
	p *chess.Position,
	move chess.Move,
	depth, ply, alpha, beta int,
	index int,
	deadline time.Time,
	state *SearchState,
) (int, bool) {

	reduce := 0

	if index >= lmrFullMoves {
		quiet := isQuiet(move)

		if quiet && !p.InCheck(p.SideToMove) {
			reduce = lmrReduction(index, depth, quiet)
			if reduce > 1 && state != nil && state.killers.isKiller(ply-1, move) >= 0 {
				reduce--
			}

			if expLMR && reduce > 0 && state != nil {
				if beta-alpha == 1 {
					reduce++
				}

				reduce -= state.quietScore(p.SideToMove, move, ply-1) / 500
				reduce = min(max(reduce, 0), depth-1)

				// Near the leaves a ply is most of what is left.
				if depth <= 3 {
					reduce = min(reduce, 1)
				}
			}
		}
	}

	state.setPlayed(ply, move)

	undo := p.MakeMove(move)

	if reduce > 0 && p.InCheck(p.SideToMove) {
		reduce = 0
	}

	score, ok := searchChild(p, depth, ply, alpha, beta, reduce, index == 0, deadline, state)

	p.UnmakeMove(move, undo)

	return score, ok
}

// searchChild searches the position after a move, from the mover's point of view.
func searchChild(
	p *chess.Position,
	depth, ply, alpha, beta, reduce int,
	first bool,
	deadline time.Time,
	state *SearchState,
) (int, bool) {
	if first || (!UsePVS && reduce == 0) {
		s, ok := negamaxSearch(p, depth, ply, -beta, -alpha, deadline, state, true)
		return -s, ok
	}

	probeBeta := alpha + 1
	if !UsePVS {
		probeBeta = beta
	}

	s, ok := negamaxSearch(p, depth-reduce, ply, -probeBeta, -alpha, deadline, state, true)

	if ok && reduce > 0 && -s > alpha {
		s, ok = negamaxSearch(p, depth, ply, -probeBeta, -alpha, deadline, state, true)
	}

	if ok && probeBeta < beta && -s > alpha && -s < beta {
		s, ok = negamaxSearch(p, depth, ply, -beta, -alpha, deadline, state, true)
	}

	return -s, ok
}
