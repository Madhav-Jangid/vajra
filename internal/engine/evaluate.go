package engine

import (
	"math/bits"

	"vajra/internal/chess"
)

// Piece values for the search: move ordering, exchanges and pruning. The
// evaluation has its own in the weight table.
const (
	PawnValue   = 100
	KnightValue = 320
	BishopValue = 330
	RookValue   = 500
	QueenValue  = 900
	KingValue   = 20000
)

type EvalBreakdown struct {
	Material      int
	PieceSquare   int
	PawnStructure int
	PassedPawns   int
	Pieces        int
	Mobility      int
	Threats       int
	KingSafety    int
}

func (e EvalBreakdown) Total() int {
	return e.Material +
		e.PieceSquare +
		e.PawnStructure +
		e.PassedPawns +
		e.Pieces +
		e.Mobility +
		e.Threats +
		e.KingSafety
}

const (
	maxPhase  = 24
	fullScale = 64

	// Opposite-coloured bishops with only pawns beside them are hard to win.
	oppositeBishopScale = 36
)

const fileA uint64 = 0x0101010101010101

func fileMask(file int) uint64 {
	if file < 0 || file > 7 {
		return 0
	}

	return fileA << uint(file)
}

func gamePhase(b *chess.PieceBoards) int {
	phase := bits.OnesCount64(uint64(b.WhiteKnights|b.BlackKnights|b.WhiteBishops|b.BlackBishops)) +
		2*bits.OnesCount64(uint64(b.WhiteRooks|b.BlackRooks)) +
		4*bits.OnesCount64(uint64(b.WhiteQueens|b.BlackQueens))

	return min(phase, maxPhase)
}

func relRank(sq int, color chess.Color) int {
	if color == chess.White {
		return sq / 8
	}

	return 7 - sq/8
}

// aheadOf is all squares on the ranks in front of a square.
func aheadOf(sq int, color chess.Color) uint64 {
	rank := sq / 8

	if color == chess.Black {
		return uint64(1)<<uint(8*rank) - 1
	}

	if rank == 7 {
		return 0
	}

	return ^uint64(0) << uint(8*(rank+1))
}

// The parts of an EvalBreakdown.
const (
	partMaterial = iota
	partSquares
	partPawns
	partPassed
	partPieces
	partMobility
	partThreats
	partKing
	numParts
)

// evaluator adds up the evaluation. Every term goes through add, so that the
// tuner sees exactly what the engine counts.
type evaluator struct {
	parts [numParts]pair
	trace *Trace

	phase, scale, mopUp int
}

func (e *evaluator) add(part, weight, count int) {
	w, sum := &weights[weight], &e.parts[part]
	sum.mg += w.mg * count
	sum.eg += w.eg * count

	if e.trace != nil {
		e.trace.Counts[weight] += count
	}
}

// army is what one side has, and what its pieces attack.
type army struct {
	color chess.Color
	sign  int // 1 for White, -1 for Black
	flip  int // turns a square into the same one from White's side

	pawns  uint64
	pieces [4]uint64 // knights, bishops, rooks, queens
	all    uint64
	king   int // -1 without a king

	pawnAttacks  uint64
	minorAttacks uint64
	rookAttacks  uint64
	attacks      uint64    // of everything, king and pawns included
	checks       [4]uint64 // squares from which a kind of piece could give check

	attackers, attackWeight int // pieces that reach the squares around the enemy king
}

func newArmy(color chess.Color, pawns, knights, bishops, rooks, queens, king chess.Bitboard) army {
	a := army{
		color:  color,
		sign:   1,
		pawns:  uint64(pawns),
		pieces: [4]uint64{uint64(knights), uint64(bishops), uint64(rooks), uint64(queens)},
		all:    uint64(pawns | knights | bishops | rooks | queens | king),
		king:   kingSquareOf(king),
	}

	if color == chess.Black {
		a.sign, a.flip = -1, 56
	}

	a.pawnAttacks = pawnAttacks(a.pawns, color)
	a.attacks = a.pawnAttacks

	if a.king >= 0 {
		a.attacks |= kingRing[a.king]
	}

	return a
}

func (e *evaluator) run(p *chess.Position) {
	b := &p.Board

	e.phase = gamePhase(b)
	e.scale = endgameScale(b)

	w := newArmy(chess.White, b.WhitePawns, b.WhiteKnights, b.WhiteBishops, b.WhiteRooks, b.WhiteQueens, b.WhiteKing)
	k := newArmy(chess.Black, b.BlackPawns, b.BlackKnights, b.BlackBishops, b.BlackRooks, b.BlackQueens, b.BlackKing)
	occ := w.all | k.all

	// The later terms need to know what both sides attack.
	e.pieces(&w, &k, occ)
	e.pieces(&k, &w, occ)

	e.pawns(&w, &k, occ)
	e.pawns(&k, &w, occ)
	e.threats(&w, &k)
	e.threats(&k, &w)
	e.king(&w, &k)
	e.king(&k, &w)

	if e.phase <= mopUpMaxPhase {
		e.mopUp = kingCornerMopUp(b, e.phase, w.material(), k.material())
	}
}

func (a *army) material() int {
	return bits.OnesCount64(a.pawns)*PawnValue +
		bits.OnesCount64(a.pieces[0])*KnightValue +
		bits.OnesCount64(a.pieces[1])*BishopValue +
		bits.OnesCount64(a.pieces[2])*RookValue +
		bits.OnesCount64(a.pieces[3])*QueenValue
}

func (e *evaluator) placed(a *army, kind, sq int) {
	e.add(partMaterial, wMaterial+kind, a.sign)
	e.add(partSquares, wSquares+64*kind+(sq^a.flip), a.sign)
}

// kingAttackWeight is how much each kind of piece counts in an attack.
var kingAttackWeight = [4]int{2, 2, 3, 5}

func (e *evaluator) pieces(a, enemy *army, occ uint64) {
	safe := ^a.all &^ enemy.pawnAttacks

	var ring uint64

	var checking [4]uint64

	if enemy.king >= 0 {
		ring = kingRing[enemy.king]
		diagonal, straight := bishopAttacks(enemy.king, occ), rookAttacks(enemy.king, occ)
		checking = [4]uint64{knightAttacks[enemy.king], diagonal, straight, diagonal | straight}
	}

	for kind, pieces := range a.pieces {
		for ; pieces != 0; pieces &= pieces - 1 {
			sq := bits.TrailingZeros64(pieces)

			e.placed(a, kind+1, sq)

			var attacks uint64

			switch kind {
			case 0:
				attacks = knightAttacks[sq]
			case 1:
				attacks = bishopAttacks(sq, occ)
			case 2:
				attacks = rookAttacks(sq, occ)
			default:
				attacks = rookAttacks(sq, occ) | bishopAttacks(sq, occ)
			}

			a.attacks |= attacks
			a.checks[kind] |= attacks & checking[kind]

			if attacks&ring != 0 {
				a.attackers++
				a.attackWeight += kingAttackWeight[kind]
			}

			reach := attacks & safe
			e.add(partMobility, wMobility+kind*mobilityRange+bits.OnesCount64(reach), a.sign)

			if enemy.pawnAttacks&(1<<uint(sq)) != 0 {
				e.add(partThreats, wPawnThreat+kind, a.sign)

				// Taking the pawn does not count as an escape.
				if reach&^enemy.pawns == 0 {
					e.add(partThreats, wTrapped+kind, a.sign)
				}
			}

			switch kind {
			case 0, 1:
				a.minorAttacks |= attacks

				if a.outpost(enemy, sq) {
					e.add(partPieces, wOutpost+kind, a.sign)
				}
			case 2:
				a.rookAttacks |= attacks
				file := fileMask(sq % 8)

				if a.pawns&file == 0 {
					if enemy.pawns&file == 0 {
						e.add(partPieces, wRookOpen, a.sign)
					} else {
						e.add(partPieces, wRookHalfOpen, a.sign)
					}
				}

				if relRank(sq, a.color) == 6 {
					e.add(partPieces, wRookSeventh, a.sign)
				}
			}
		}
	}

	if bits.OnesCount64(a.pieces[1]) >= 2 {
		e.add(partPieces, wBishopPair, a.sign)
	}
}

// outpost is a square on ranks 4 to 6 that a pawn guards and that no enemy pawn
// can ever attack.
func (a *army) outpost(enemy *army, sq int) bool {
	if r := relRank(sq, a.color); r < 3 || r > 5 || a.pawnAttacks&(1<<uint(sq)) == 0 {
		return false
	}

	beside := fileMask(sq%8-1) | fileMask(sq%8+1)

	return enemy.pawns&beside&aheadOf(sq, a.color) == 0
}

func (e *evaluator) pawns(a, enemy *army, occ uint64) {
	for left := a.pawns; left != 0; left &= left - 1 {
		sq := bits.TrailingZeros64(left)
		file, rank := sq%8, relRank(sq, a.color)

		e.placed(a, 0, sq)

		if rank == 0 || rank == 7 {
			continue // cannot happen in a game
		}

		stop := sq + 8*a.sign
		ahead := aheadOf(sq, a.color)
		beside := fileMask(file-1) | fileMask(file+1)
		sameRank := uint64(0xff) << uint(sq&^7)

		if a.pawns&fileMask(file)&ahead != 0 {
			e.add(partPawns, wDoubled, a.sign)
		}

		near := beside & (uint64(5) << uint(sq) >> 1) & sameRank // the squares left and right

		switch {
		case a.pawns&beside == 0:
			e.add(partPawns, wIsolated, a.sign)
		case a.pawnAttacks&(1<<uint(sq)) != 0 || a.pawns&near != 0:
			e.add(partPawns, wConnected+rank, a.sign)
		case a.pawns&beside&^ahead == 0 && enemy.pawnAttacks&(1<<uint(stop)) != 0:
			e.add(partPawns, wBackward, a.sign)
		}

		if enemy.pawns&(beside|fileMask(file))&ahead != 0 {
			continue
		}

		e.add(partPassed, wPassed+rank, a.sign)

		if occ&(1<<uint(stop)) != 0 {
			e.add(partPassed, wPassedBlocked+rank, a.sign)
		}

		if rank >= 3 && a.king >= 0 && enemy.king >= 0 {
			e.add(partPassed, wPassedOwnKing+rank, a.sign*squareDistance(a.king, stop))
			e.add(partPassed, wPassedEnemyKing+rank, a.sign*squareDistance(enemy.king, stop))
		}
	}
}

func (e *evaluator) threats(a, enemy *army) {
	if n := bits.OnesCount64(a.minorAttacks & enemy.pieces[2]); n > 0 {
		e.add(partThreats, wMinorOnRook, a.sign*n)
	}

	if n := bits.OnesCount64(a.minorAttacks & enemy.pieces[3]); n > 0 {
		e.add(partThreats, wMinorOnQueen, a.sign*n)
	}

	if n := bits.OnesCount64(a.rookAttacks & enemy.pieces[3]); n > 0 {
		e.add(partThreats, wRookOnQueen, a.sign*n)
	}

	pieces := enemy.pieces[0] | enemy.pieces[1] | enemy.pieces[2] | enemy.pieces[3]

	if n := bits.OnesCount64(pieces & a.attacks &^ enemy.attacks); n > 0 {
		e.add(partThreats, wHanging, a.sign*n)
	}
}

func (e *evaluator) king(a, enemy *army) {
	if a.king < 0 {
		return
	}

	e.add(partSquares, wSquares+64*5+(a.king^a.flip), a.sign)

	// One piece alone is no attack.
	if enemy.attackers >= 2 {
		e.add(partKing, wKingAttack+min(enemy.attackWeight, kingAttackRange-1), a.sign)
	}

	for kind, checks := range enemy.checks {
		if checks&^a.attacks&^enemy.all != 0 {
			e.add(partKing, wSafeCheck+kind, a.sign)
		}
	}

	rank := relRank(a.king, a.color)

	if rank > 1 {
		e.add(partKing, wKingExposed, a.sign*(rank-1))

		return
	}

	for f := a.king%8 - 1; f <= a.king%8+1; f++ {
		if f < 0 || f > 7 {
			continue
		}

		switch {
		case pawnAt(a.pawns, f, rank+1, a.color):
			e.add(partKing, wShieldNear, a.sign)
		case pawnAt(a.pawns, f, rank+2, a.color):
			e.add(partKing, wShieldFar, a.sign)
		default:
			e.add(partKing, wShieldMissing, a.sign)
		}

		if a.pawns&fileMask(f) == 0 {
			e.add(partKing, wKingOpenFile, a.sign)
		}
	}
}

func pawnAt(pawns uint64, file, relativeRank int, color chess.Color) bool {
	if relativeRank < 0 || relativeRank > 7 {
		return false
	}

	rank := relativeRank
	if color == chess.Black {
		rank = 7 - relativeRank
	}

	return pawns&(uint64(1)<<uint(rank*8+file)) != 0
}

const lightSquares uint64 = 0x55aa55aa55aa55aa

// endgameScale is how much of the endgame score counts, out of fullScale.
func endgameScale(b *chess.PieceBoards) int {
	if b.WhiteKnights|b.BlackKnights|b.WhiteRooks|b.BlackRooks|b.WhiteQueens|b.BlackQueens != 0 {
		return fullScale
	}

	w, k := uint64(b.WhiteBishops), uint64(b.BlackBishops)

	if bits.OnesCount64(w) == 1 && bits.OnesCount64(k) == 1 && (w&lightSquares == 0) != (k&lightSquares == 0) {
		return oppositeBishopScale
	}

	return fullScale
}

func EvaluateBreakdown(p *chess.Position) EvalBreakdown {
	var e evaluator

	e.run(p)

	part := func(i int) int {
		return (e.parts[i].mg*e.phase*fullScale + e.parts[i].eg*(maxPhase-e.phase)*e.scale) / (maxPhase * fullScale)
	}

	return EvalBreakdown{
		Material:      part(partMaterial),
		PieceSquare:   part(partSquares),
		PawnStructure: part(partPawns),
		PassedPawns:   part(partPassed),
		Pieces:        part(partPieces) + e.mopUp,
		Mobility:      part(partMobility),
		Threats:       part(partThreats),
		KingSafety:    part(partKing),
	}
}

func Evaluate(p *chess.Position) int {
	if score, ok := kpkScore(p); ok {
		return score
	}

	return EvaluateBreakdown(p).Total()
}

func pieceValue(piece chess.PieceType) int {
	switch piece {
	case chess.WhitePawn, chess.BlackPawn:
		return PawnValue

	case chess.WhiteKnight, chess.BlackKnight:
		return KnightValue

	case chess.WhiteBishop, chess.BlackBishop:
		return BishopValue

	case chess.WhiteRook, chess.BlackRook:
		return RookValue

	case chess.WhiteQueen, chess.BlackQueen:
		return QueenValue

	case chess.WhiteKing, chess.BlackKing:

		return KingValue

	default:
		return 0
	}
}
