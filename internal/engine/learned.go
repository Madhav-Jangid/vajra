package engine

import "vajra/internal/chess"

// learnedTables hold what a search has learned beyond the plain history. They
// are large, so a search state gets them only when they are first needed.
type learnedTables struct {
	captures     [13][64][13]int32           // moving piece, target, captured piece
	continuation [2][13 * 64][13 * 64]int16  // earlier move, this move
	correction   [2][correctionEntries]int32 // side to move, pawn structure
}

const (
	correctionEntries = 1 << 14 // a power of two
	correctionGrain   = 256     // fractions of a centipawn
	correctionLimit   = 64      // centipawns
)

func (s *SearchState) tables() *learnedTables {
	if s.learned == nil {
		s.learned = &learnedTables{}
	}

	return s.learned
}

// towards moves a score towards its limit, more slowly the closer it is.
func towards(score, bonus int) int {
	return score + bonus - score*absInt(bonus)/maxHistory
}

func (s *SearchState) captureScore(m chess.Move) int {
	return int(s.tables().captures[m.Piece][m.To][m.Captured])
}

func (s *SearchState) learnCapture(m chess.Move, bonus int) {
	e := &s.tables().captures[m.Piece][m.To][m.Captured]
	*e = int32(towards(int(*e), bonus))
}

func moveIndex(m chess.Move) int { return int(m.Piece)*64 + int(m.To) }

// followUps is how well a move did after each of the two moves before the node
// at ply: the opponent's last move and the own move before that.
func (s *SearchState) followUps(ply int, m chess.Move) int {
	sum := 0

	for back := 0; back < 2; back++ {
		if prev, ok := s.earlier(ply, back); ok {
			sum += int(s.tables().continuation[back][moveIndex(prev)][moveIndex(m)])
		}
	}

	return sum
}

func (s *SearchState) learnFollowUp(ply int, m chess.Move, bonus int) {
	for back := 0; back < 2; back++ {
		if prev, ok := s.earlier(ply, back); ok {
			e := &s.tables().continuation[back][moveIndex(prev)][moveIndex(m)]
			*e = int16(towards(int(*e), bonus))
		}
	}
}

// earlier is the move played back+1 plies before the node at ply. There is none
// near the root and after a null move.
func (s *SearchState) earlier(ply, back int) (chess.Move, bool) {
	at := ply - back
	if at < 1 || at >= MaxPly {
		return chess.Move{}, false
	}

	return s.played[at], s.played[at].Piece != chess.Empty
}

// quietScore is how well a quiet move has done before, within 1.5*maxHistory.
func (s *SearchState) quietScore(color chess.Color, m chess.Move, ply int) int {
	score := s.history.get(color, m)

	if expContinuation && UseLMR {
		score = (score + s.followUps(ply, m)) / 2
	}

	return score
}

// learn updates the histories after best caused a cutoff. The moves tried before
// it did not, so they count for less next time.
func (s *SearchState) learn(color chess.Color, best chess.Move, tried []chess.Move, ply, depth int) {
	bonus := min(depth*depth, maxHistory)

	if isQuiet(best) {
		s.history.update(color, best, depth)

		if expContinuation && UseLMR {
			s.learnFollowUp(ply, best, bonus)
		}
	} else if expCaptures && UseLMR {
		s.learnCapture(best, bonus)
	}

	for _, m := range tried {
		switch {
		case !isQuiet(m):
			if expCaptures && UseLMR {
				s.learnCapture(m, -bonus)
			}
		case isQuiet(best):
			if expMalus {
				s.history.penalize(color, m, depth)
			}

			if expContinuation && UseLMR {
				s.learnFollowUp(ply, m, -bonus)
			}
		}
	}
}

func (s *SearchState) correctionFor(p *chess.Position) *int32 {
	key := uint64(p.Board.WhitePawns)*0x9e3779b97f4a7c15 ^ uint64(p.Board.BlackPawns)*0xc2b2ae3d27d4eb4f
	key ^= key >> 32

	side := 0
	if p.SideToMove == chess.Black {
		side = 1
	}

	return &s.tables().correction[side][key%correctionEntries]
}

// staticScore is the evaluation for the side to move, corrected by how far it
// was off in earlier searches with the same pawns.
func (s *SearchState) staticScore(p *chess.Position) int {
	score := evalSide(p)

	if expCorrection && UseLMR {
		score += int(*s.correctionFor(p)) / correctionGrain
	}

	return score
}

// learnCorrection remembers how far the static score was from the search result.
func (s *SearchState) learnCorrection(p *chess.Position, static, result, depth int) {
	e := s.correctionFor(p)
	weight := min(depth+1, 16)
	miss := min(max(result-static, -4*correctionLimit), 4*correctionLimit)

	// The static score already holds the old correction, so aim at their sum.
	target := int(*e) + miss*correctionGrain
	updated := (int(*e)*(256-weight) + target*weight) / 256

	*e = int32(min(max(updated, -correctionLimit*correctionGrain), correctionLimit*correctionGrain))
}
