package engine

import "vajra/internal/chess"

// Move scores, best first: the table move, captures that do not lose material,
// killers, the countermove, quiet moves by history, losing captures.
const (
	tableMoveScore   = 1 << 28
	countermoveBonus = 1500
	losingOffset     = -100000
)

// movePicker hands out moves best first. It looks for the next one only when
// asked, because most nodes are cut off after a few moves.
type movePicker struct {
	p      *chess.Position
	moves  []chess.Move
	scores []int
	next   int
}

// pickMoves scores the moves of a node. The scores live in an arena beside the
// moves, which the caller cuts back together with it.
func (s *SearchState) pickMoves(p *chess.Position, moves []chess.Move, tableMove chess.Move, ply int) movePicker {
	base := len(s.scores)

	for _, m := range moves {
		score := 0

		if UseMoveOrdering {
			score = s.moveScore(m, p.SideToMove, ply)

			if UseKillers && isQuiet(m) && sameMove(m, s.countermove(ply)) {
				score += countermoveBonus
			}
		}

		if sameMove(m, tableMove) && UseMoveOrdering {
			score = tableMoveScore
		}

		s.scores = append(s.scores, score)
	}

	return movePicker{p: p, moves: moves, scores: s.scores[base:]}
}

// pick returns the best move not yet handed out.
func (mp *movePicker) pick() (chess.Move, bool) {
	for mp.next < len(mp.moves) {
		best := mp.next

		for i := best + 1; i < len(mp.moves); i++ {
			if mp.scores[i] > mp.scores[best] {
				best = i
			}
		}

		m := mp.moves[best]

		// Work out whether a capture loses material only when its turn comes.
		if mp.scores[best] >= captureOffset && mp.scores[best] < tableMoveScore && mayLose(m) && see(mp.p, m) < 0 {
			mp.scores[best] += losingOffset

			continue
		}

		// Shift instead of swapping, so equal moves keep their order.
		score := mp.scores[best]
		copy(mp.moves[mp.next+1:best+1], mp.moves[mp.next:best])
		copy(mp.scores[mp.next+1:best+1], mp.scores[mp.next:best])
		mp.moves[mp.next], mp.scores[mp.next] = m, score
		mp.next++

		return m, true
	}

	return chess.Move{}, false
}

// mayLose is false for captures of something at least as valuable.
func mayLose(m chess.Move) bool {
	return pieceValue(m.Captured) < pieceValue(m.Piece)
}

// countermove is the quiet move that last refuted the move leading to this node.
func (s *SearchState) countermove(ply int) chess.Move {
	if ply < 0 || ply >= MaxPly {
		return chess.Move{}
	}

	prev := s.played[ply]

	return s.counters[prev.Piece][prev.To]
}

func (s *SearchState) storeCountermove(ply int, m chess.Move) {
	if ply < 0 || ply >= MaxPly || s.played[ply].Piece == chess.Empty {
		return
	}

	prev := s.played[ply]
	s.counters[prev.Piece][prev.To] = m
}

// setPlayed records the move that leads to the node at ply.
func (s *SearchState) setPlayed(ply int, m chess.Move) {
	if ply >= 0 && ply < MaxPly {
		s.played[ply] = m
	}
}
