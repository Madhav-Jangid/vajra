package engine

import (
	"math/bits"

	"vajra/internal/chess"
)

var (
	knightMobility = mobilityTerm{mg: 4, eg: 4, baseline: 4}
	bishopMobility = mobilityTerm{mg: 3, eg: 3, baseline: 5}
	rookMobility   = mobilityTerm{mg: 2, eg: 4, baseline: 6}
	queenMobility  = mobilityTerm{mg: 1, eg: 2, baseline: 9}
)

type mobilityTerm struct {
	mg, eg, baseline int
}

func (m *mobilityTerm) score(squares, phase int) int {
	d := squares - m.baseline

	return taper(m.mg*d, m.eg*d, phase)
}

const (
	notFileA uint64 = ^fileA
	notFileH uint64 = ^(fileA << 7)
)

var (
	knightAttacks [64]uint64
)

func init() {
	jumps := [8][2]int{{1, 2}, {2, 1}, {2, -1}, {1, -2}, {-1, -2}, {-2, -1}, {-2, 1}, {-1, 2}}

	for sq := 0; sq < 64; sq++ {
		for _, j := range jumps {
			f, r := sq%8+j[0], sq/8+j[1]

			if f >= 0 && f < 8 && r >= 0 && r < 8 {
				knightAttacks[sq] |= 1 << uint(r*8+f)
			}
		}
	}
}

func bishopAttacks(sq int, occ uint64) uint64 {
	return uint64(chess.BishopAttacks(sq, chess.Bitboard(occ)))
}

func rookAttacks(sq int, occ uint64) uint64 {
	return uint64(chess.RookAttacks(sq, chess.Bitboard(occ)))
}

func pawnAttacks(pawns uint64, color chess.Color) uint64 {
	if color == chess.White {
		return (pawns&notFileH)<<9 | (pawns&notFileA)<<7
	}

	return (pawns&notFileH)>>7 | (pawns&notFileA)>>9
}

const (
	pawnThreatDivisor = 4
	trappedDivisor    = 3
)

func threatPenalty(value, safeSquares int) int {
	p := (value - PawnValue) / pawnThreatDivisor

	if safeSquares == 0 {
		p += value / trappedDivisor
	}

	return p
}

func mobilityScore(
	knights, bishops, rooks, queens chess.Bitboard,
	ownOcc, occ, enemyPawnAtk, enemyPawnOcc uint64,
	phase int,
) (mobility, threats int) {

	safe := ^ownOcc &^ enemyPawnAtk

	visit := func(sq int, attacks uint64, term *mobilityTerm, value int) {
		reach := attacks & safe
		mobility += term.score(bits.OnesCount64(reach), phase)

		if enemyPawnAtk&(uint64(1)<<uint(sq)) != 0 {
			threats -= threatPenalty(value, bits.OnesCount64(reach&^enemyPawnOcc))
		}
	}

	for b := uint64(knights); b != 0; b &= b - 1 {
		sq := bits.TrailingZeros64(b)
		visit(sq, knightAttacks[sq], &knightMobility, KnightValue)
	}

	for b := uint64(bishops); b != 0; b &= b - 1 {
		sq := bits.TrailingZeros64(b)
		visit(sq, bishopAttacks(sq, occ), &bishopMobility, BishopValue)
	}

	for b := uint64(rooks); b != 0; b &= b - 1 {
		sq := bits.TrailingZeros64(b)
		visit(sq, rookAttacks(sq, occ), &rookMobility, RookValue)
	}

	for b := uint64(queens); b != 0; b &= b - 1 {
		sq := bits.TrailingZeros64(b)
		visit(sq, rookAttacks(sq, occ)|bishopAttacks(sq, occ), &queenMobility, QueenValue)
	}

	return mobility, threats
}

var kingRing [64]uint64

func init() {
	for sq := 0; sq < 64; sq++ {
		for df := -1; df <= 1; df++ {
			for dr := -1; dr <= 1; dr++ {
				f, r := sq%8+df, sq/8+dr

				if f >= 0 && f < 8 && r >= 0 && r < 8 {
					kingRing[sq] |= 1 << uint(r*8+f)
				}
			}
		}
	}
}

const maxKingDanger = 400

func kingDanger(
	knights, bishops, rooks, queens chess.Bitboard,
	occ uint64,
	kingSq int,
) int {

	if kingSq < 0 || kingSq > 63 {
		return 0
	}

	ring := kingRing[kingSq]
	units, attackers := 0, 0

	for b := uint64(knights); b != 0; b &= b - 1 {
		if knightAttacks[bits.TrailingZeros64(b)]&ring != 0 {
			units += 2
			attackers++
		}
	}

	for b := uint64(bishops); b != 0; b &= b - 1 {
		if bishopAttacks(bits.TrailingZeros64(b), occ)&ring != 0 {
			units += 2
			attackers++
		}
	}

	for b := uint64(rooks); b != 0; b &= b - 1 {
		if rookAttacks(bits.TrailingZeros64(b), occ)&ring != 0 {
			units += 3
			attackers++
		}
	}

	for b := uint64(queens); b != 0; b &= b - 1 {
		sq := bits.TrailingZeros64(b)

		if (rookAttacks(sq, occ)|bishopAttacks(sq, occ))&ring != 0 {
			units += 5
			attackers++
		}
	}

	if attackers < 2 {
		return units
	}

	return min(units*attackers*4, maxKingDanger)
}

func kingSquareOf(king chess.Bitboard) int {
	if king == 0 {
		return -1
	}

	return bits.TrailingZeros64(uint64(king))
}
