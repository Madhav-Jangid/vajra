package engine

import (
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
