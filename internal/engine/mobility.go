package engine

import (
	"math/bits"

	"vajra/internal/chess"
)

const (
	notFileA uint64 = ^fileA
	notFileH uint64 = ^(fileA << 7)
)

var (
	knightAttacks [64]uint64
	kingRing      [64]uint64 // the square of the king and those around it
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

func kingSquareOf(king chess.Bitboard) int {
	if king == 0 {
		return -1
	}

	return bits.TrailingZeros64(uint64(king))
}
