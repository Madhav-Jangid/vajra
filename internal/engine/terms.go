package engine

import (
	"fmt"
	"io"

	"vajra/internal/chess"
)

// pair is a weight, or a sum of weights, for the middlegame and the endgame.
type pair struct {
	mg, eg int
}

// The place of each term in the weight table. A group with several entries is
// indexed by square, rank, kind of piece or number, as weightGroups says. Kinds
// of piece count knight, bishop, rook, queen from 0.
const (
	wMaterial        = 0 // pawn first, then the four kinds
	wSquares         = wMaterial + 5
	wDoubled         = wSquares + 6*64
	wIsolated        = wDoubled + 1
	wBackward        = wIsolated + 1
	wConnected       = wBackward + 1
	wPassed          = wConnected + 8
	wPassedBlocked   = wPassed + 8
	wPassedOwnKing   = wPassedBlocked + 8
	wPassedEnemyKing = wPassedOwnKing + 8
	wBishopPair      = wPassedEnemyKing + 8
	wRookOpen        = wBishopPair + 1
	wRookHalfOpen    = wRookOpen + 1
	wRookSeventh     = wRookHalfOpen + 1
	wOutpost         = wRookSeventh + 1 // knight, bishop
	wMobility        = wOutpost + 2
	wPawnThreat      = wMobility + 4*mobilityRange
	wTrapped         = wPawnThreat + 4
	wMinorOnRook     = wTrapped + 4
	wMinorOnQueen    = wMinorOnRook + 1
	wRookOnQueen     = wMinorOnQueen + 1
	wHanging         = wRookOnQueen + 1
	wShieldNear      = wHanging + 1
	wShieldFar       = wShieldNear + 1
	wShieldMissing   = wShieldFar + 1
	wKingExposed     = wShieldMissing + 1
	wKingOpenFile    = wKingExposed + 1
	wKingAttack      = wKingOpenFile + 1
	wSafeCheck       = wKingAttack + kingAttackRange

	NumWeights = wSafeCheck + 4

	mobilityRange   = 28 // a queen reaches at most 27 squares
	kingAttackRange = 32
)

// weightGroups describes the table for WriteWeights, in order and without gaps.
var weightGroups = []struct {
	title      string
	size, wide int
}{
	{"material: pawn, knight, bishop, rook, queen", 5, 5},
	{"pawn squares, a1 to h8", 64, 8},
	{"knight squares, a1 to h8", 64, 8},
	{"bishop squares, a1 to h8", 64, 8},
	{"rook squares, a1 to h8", 64, 8},
	{"queen squares, a1 to h8", 64, 8},
	{"king squares, a1 to h8", 64, 8},
	{"doubled, isolated, backward pawn", 3, 3},
	{"connected pawn by rank", 8, 8},
	{"passed pawn by rank", 8, 8},
	{"passed pawn that is blocked, by rank", 8, 8},
	{"passed pawn: per step of the own king from the square ahead, by rank", 8, 8},
	{"passed pawn: per step of the enemy king from the square ahead, by rank", 8, 8},
	{"bishop pair, rook on open file, on half-open file, on the seventh, knight outpost, bishop outpost", 6, 6},
	{"knight mobility by number of squares", mobilityRange, 7},
	{"bishop mobility by number of squares", mobilityRange, 7},
	{"rook mobility by number of squares", mobilityRange, 7},
	{"queen mobility by number of squares", mobilityRange, 7},
	{"attacked by a pawn: knight, bishop, rook, queen", 4, 4},
	{"the same without a safe square", 4, 4},
	{"minor piece attacks rook, minor piece attacks queen, rook attacks queen, attacked piece is undefended", 4, 4},
	{"king: pawn right in front, pawn two in front, no pawn there, per rank left behind, no own pawn on a file", 5, 5},
	{"attack on the king by weight of the attackers", kingAttackRange, 8},
	{"safe check by knight, bishop, rook, queen", 4, 4},
}

// Weights returns the weight table as {middlegame, endgame} pairs.
func Weights() [NumWeights][2]int {
	var out [NumWeights][2]int

	for i, w := range weights {
		out[i] = [2]int{w.mg, w.eg}
	}

	return out
}

// MiddlegameOnly tells the tuner which weights must stay zero in the endgame: the
// shelter of a king matters only while there are pieces to hide from.
func MiddlegameOnly(weight int) bool {
	return weight >= wShieldNear && weight <= wKingOpenFile
}

// FollowsOn reports whether a weight is the next step of the one before it: the same
// piece with one more square to go to. Steps that no piece can reach are left out.
func FollowsOn(weight int) bool {
	i := weight - wMobility

	if i < 0 || i >= 4*mobilityRange {
		return false
	}

	most := [4]int{8, 13, 14, 27}
	squares := i % mobilityRange

	return squares > 0 && squares <= most[i/mobilityRange]
}

// WriteWeights writes a weight table as the source file weights.go.
func WriteWeights(out io.Writer, values [NumWeights][2]int) error {
	text := "package engine\n\n" +
		"// weights holds every number of the evaluation as {middlegame, endgame}, in the\n" +
		"// order of the constants in terms.go. cmd/tune writes this file.\n" +
		"var weights = [NumWeights]pair{\n"

	next := 0

	for _, group := range weightGroups {
		text += "\t// " + group.title + "\n"

		for i := 0; i < group.size; i++ {
			switch {
			case i%group.wide == 0:
				text += "\t"
			default:
				text += " "
			}

			text += fmt.Sprintf("{%d, %d},", values[next][0], values[next][1])
			next++

			if i%group.wide == group.wide-1 || i == group.size-1 {
				text += "\n"
			}
		}
	}

	_, err := io.WriteString(out, text+"}\n")

	return err
}

// Trace takes an evaluation apart for the tuner. The score is
//
//	Offset + the sum over all weights of Counts * (MG*middlegame + EG*endgame)
//
// up to rounding.
type Trace struct {
	Counts [NumWeights]int
	MG, EG float64
	Offset float64
}

// TraceEvaluate fills in how the score of a position comes about. It reports false
// for positions that Evaluate looks up instead.
func TraceEvaluate(p *chess.Position, t *Trace) bool {
	if _, ok := kpkScore(p); ok {
		return false
	}

	*t = Trace{}

	var e evaluator

	e.trace = t
	e.run(p)

	t.MG = float64(e.phase) / maxPhase
	t.EG = float64(maxPhase-e.phase) / maxPhase * float64(e.scale) / fullScale
	t.Offset = float64(e.mopUp)

	return true
}
