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

// qsearch resolves captures and promotions until the position is quiet.
//
// With UseLMR off it is the plain, exact form: static score or any capture. With
// it on, a side in check must answer the check with any legal move, hopeless
// captures are skipped and results go through the transposition table.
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

	selective := UseLMR
	inCheck := p.InCheck(p.SideToMove)
	evading := selective && inCheck && ply < MaxPly

	var (
		key       uint64
		knownMove chess.Move
	)

	if selective {
		key = transpositionKey(p)

		if entry, hit := TT.Probe(key); hit {
			score := scoreFromTT(entry.Score, ply)

			if entry.Flag == TTExact ||
				entry.Flag == TTLowerBound && score >= beta ||
				entry.Flag == TTUpperBound && score <= alpha {
				return score, true
			}

			knownMove = entry.BestMove
		}
	}

	best := -MateScore + ply
	standPat := best

	if !evading {
		standPat = state.staticScore(p)

		// Good enough already, unless the side to move has no move at all. With
		// pieces on the board and no check that is too rare to look for.
		if standPat >= beta && (selective && !inCheck && nonPawnPieceCount(p, p.SideToMove) > 0 || p.CanMove()) {
			return standPat, true
		}
	}

	base := len(state.arena)
	defer func() { state.arena = state.arena[:base] }()

	var moves []chess.Move

	if selective && !inCheck {
		state.arena = p.AppendLegalCaptures(state.arena)
		moves = state.arena[base:]

		if len(moves) == 0 && nonPawnPieceCount(p, p.SideToMove) == 0 && !p.CanMove() {
			return 0, true
		}
	} else {
		moves = state.legalMoves(p)

		if len(moves) == 0 {
			if inCheck {
				return -MateScore + ply, true
			}

			return 0, true
		}
	}

	if !evading {
		best = standPat
	}

	originalAlpha := alpha
	alpha = max(alpha, best)

	if UseMoveOrdering {
		orderCaptures(moves, state.scratch[:0])
		moves = putTTMoveFirst(moves, knownMove)
	}

	var bestMove chess.Move

	for _, move := range moves {
		if !evading {
			if !isQuiescenceMove(move) {
				continue
			}

			if selective && move.Flags&chess.Promotion == 0 {
				if most := standPat + pieceValue(move.Captured) + 200; most < alpha {
					best = max(best, most)

					continue
				}

				if see(p, move) < 0 {
					continue
				}
			}
		}

		undo := p.MakeMove(move)
		score, completed := qsearch(p, ply+1, -beta, -alpha, deadline, state)
		p.UnmakeMove(move, undo)

		if !completed {
			return 0, false
		}

		score = -score

		if score > best {
			best, bestMove = score, move
		}

		alpha = max(alpha, score)

		if alpha >= beta {
			break
		}
	}

	if selective {
		flag := TTExact

		if best >= beta {
			flag = TTLowerBound
		} else if best <= originalAlpha {
			flag = TTUpperBound
		}

		TT.Store(key, 0, scoreToTT(best, ply), flag, bestMove)
	}

	return best, true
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
