package engine

import (
	"slices"

	"vajra/internal/chess"
)

var UseHistory = true

const maxHistory = 1000

type HistoryTable struct {
	scores [2][64][64]int
}

func (h *HistoryTable) get(color chess.Color, m chess.Move) int {
	return h.scores[color][m.From][m.To]
}

func (h *HistoryTable) update(color chess.Color, m chess.Move, depth int) {
	h.add(color, m, min(depth*depth, maxHistory))
}

func (h *HistoryTable) penalize(color chess.Color, m chess.Move, depth int) {
	h.add(color, m, -min(depth*depth, maxHistory))
}

// add moves a score towards the limit, more slowly the closer it is, so that it
// stays within maxHistory and new results outweigh old ones.
func (h *HistoryTable) add(color chess.Color, m chess.Move, bonus int) {
	s := &h.scores[color][m.From][m.To]

	*s = towards(*s, bonus)
}

func towards(score, bonus int) int {
	return score + bonus - score*absInt(bonus)/maxHistory
}

// CaptureTable is the history of captures: moving piece, target, captured piece.
type CaptureTable [13][64][13]int

// learn updates the histories after best caused a cutoff. The moves tried before
// it did not, so they count for less next time.
func (s *SearchState) learn(color chess.Color, best chess.Move, tried []chess.Move, depth int) {
	bonus := min(depth*depth, maxHistory)

	learnCapture := func(m chess.Move, bonus int) {
		e := &s.captures[m.Piece][m.To][m.Captured]
		*e = towards(*e, bonus)
	}

	if isQuiet(best) {
		s.history.update(color, best, depth)
	} else {
		learnCapture(best, bonus)
	}

	for _, m := range tried {
		if !isQuiet(m) {
			learnCapture(m, -bonus)
		} else if isQuiet(best) {
			s.history.penalize(color, m, depth)
		}
	}
}

func isQuiet(m chess.Move) bool {
	return m.Flags&(chess.Capture|chess.Promotion) == 0
}

type scoredMove struct {
	move  chess.Move
	score int
}

func orderMoves(moves []chess.Move) {
	orderCaptures(moves, nil)
}

// orderCaptures sorts by capture value. buf is scratch space, so that scores
// are computed once per move and nothing is allocated.
func orderCaptures(moves []chess.Move, buf []scoredMove) {
	for _, m := range moves {
		buf = append(buf, scoredMove{m, moveScore(m)})
	}

	slices.SortFunc(buf, func(a, b scoredMove) int { return b.score - a.score })

	for i := range buf {
		moves[i] = buf[i].move
	}
}

var UseKillers = true

const (
	killerBonus   = 2000
	captureOffset = 10000
)

func (k *KillerTable) isKiller(ply int, m chess.Move) int {
	if ply < 0 || ply >= MaxPly {
		return -1
	}

	for slot := 0; slot < 2; slot++ {
		if sameMove(k.moves[ply][slot], m) {
			return slot
		}
	}

	return -1
}

func (k *KillerTable) store(ply int, m chess.Move) {
	if ply < 0 || ply >= MaxPly {
		return
	}

	if sameMove(k.moves[ply][0], m) {
		return
	}

	k.moves[ply][1] = k.moves[ply][0]
	k.moves[ply][0] = m
}

func orderMovesHeuristic(
	moves []chess.Move,
	color chess.Color,
	ply int,
	state *SearchState,
) {
	if state == nil || (!UseHistory && !UseKillers) {
		orderMoves(moves)
		return
	}

	buf := state.scratch[:0]

	// Insertion sort: moves with equal scores keep their order.
	for _, m := range moves {
		s := scoredMove{m, state.moveScore(m, color, ply)}
		buf = append(buf, s)

		i := len(buf) - 1
		for ; i > 0 && buf[i-1].score < s.score; i-- {
			buf[i] = buf[i-1]
		}

		buf[i] = s
	}

	for i := range buf {
		moves[i] = buf[i].move
	}
}

func (s *SearchState) moveScore(m chess.Move, color chess.Color, ply int) int {
	if !isQuiet(m) {
		score := captureOffset + moveScore(m)

		if UseLMR && m.Flags&chess.Promotion == 0 {
			score = max(score+s.captures[m.Piece][m.To][m.Captured]*4/5, captureOffset)
		}

		return score
	}

	score := 0

	if UseKillers {
		if slot := s.killers.isKiller(ply, m); slot >= 0 {
			score += killerBonus - slot
		}
	}

	if UseHistory {
		score += s.history.get(color, m)
	}

	return score
}
