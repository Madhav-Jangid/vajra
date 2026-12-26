package engine

import (
	"time"

	"vajra/internal/chess"
)

func quiescence(
	p *chess.Position,
	ply int,
	alpha int,
	beta int,
	deadline time.Time,
) (int, bool) {
	state := &SearchState{}
	defer state.flushNodes()

	return qsearch(p, ply, alpha, beta, deadline, state)
}

func qsearch(
	p *chess.Position,
	ply int,
	alpha int,
	beta int,
	deadline time.Time,
	state *SearchState,
) (int, bool) {

	if state.expired(deadline) {
		return 0, false
	}

	state.countNode()

	standPat := evalSide(p)

	// Good enough already. Mate and stalemate are the only exceptions.
	if standPat >= beta && p.CanMove() {
		return beta, true
	}

	base := len(state.arena)
	defer func() { state.arena = state.arena[:base] }()

	moves := state.legalMoves(p)

	if len(moves) == 0 {
		if p.InCheck(p.SideToMove) {
			return -MateScore + ply, true
		}

		return 0, true
	}

	if standPat > alpha {
		alpha = standPat
	}

	if UseMoveOrdering {
		orderCaptures(moves, state.scratch[:0])
	}

	for _, move := range moves {
		if !isQuiescenceMove(move) {
			continue
		}

		if UseLMR && move.Flags&chess.Promotion == 0 {
			if standPat+pieceValue(move.Captured)+200 < alpha {
				continue
			}
			if see(p, move) < 0 {
				continue
			}
		}

		undo := p.MakeMove(move)

		score, completed := qsearch(
			p,
			ply+1,
			-beta,
			-alpha,
			deadline,
			state,
		)

		p.UnmakeMove(move, undo)

		if !completed {
			return 0, false
		}

		score = -score

		if score >= beta {
			return beta, true
		}

		if score > alpha {
			alpha = score
		}
	}

	return alpha, true
}

func isQuiescenceMove(move chess.Move) bool {
	if move.Flags&chess.Capture != 0 {
		return true
	}

	if move.Flags&chess.Promotion != 0 {
		return true
	}

	return false
}
