package chess

import (
	"math/bits"
	"math/rand"
	"testing"
)

// rebuilt sets up the same position from scratch, piece by piece.
func rebuilt(p *Position) Position {
	fresh := *p
	fresh.Board = PieceBoards{}

	for piece := WhiteKing; piece <= BlackPawn; piece++ {
		for bb := uint64(*p.Board.bitboard(piece)); bb != 0; bb &= bb - 1 {
			fresh.Board.SetPiece(piece, bits.TrailingZeros64(bb))
		}
	}

	return fresh
}

func TestCachedBoardStateMatchesARebuild(t *testing.T) {
	for _, tc := range suiteFENs {
		t.Run(tc.name, func(t *testing.T) {
			p := mustFEN(t, tc.fen)

			var walk func(depth int)

			walk = func(depth int) {
				fresh := rebuilt(&p)

				if p != fresh || p.Hash() != fresh.Hash() {
					t.Fatalf("cached board state is wrong in %s", p.FEN())
				}

				if depth == 0 {
					return
				}

				for _, m := range p.AllLegalMoves() {
					undo := p.MakeMove(m)
					walk(depth - 1)
					p.UnmakeMove(m, undo)
				}
			}

			walk(3)
		})
	}
}

func TestSetPieceReplacesWhatWasThere(t *testing.T) {
	var got, want PieceBoards

	got.SetPiece(WhiteRook, 10)
	got.SetPiece(BlackPawn, 10)
	want.SetPiece(BlackPawn, 10)

	if got != want {
		t.Fatal("placing a piece on an occupied square must replace the old piece")
	}
}

func TestMagicAttacksMatchRays(t *testing.T) {
	rng := rand.New(rand.NewSource(1))

	for sq := 0; sq < 64; sq++ {
		for i := 0; i < 2000; i++ {
			occ := Bitboard(rng.Uint64())
			if i%2 == 0 {
				occ &= Bitboard(rng.Uint64())
			}

			if RookAttacks(sq, occ) != rookRayAttacks(sq, occ) {
				t.Fatalf("rook on %d with blockers %#x", sq, uint64(occ))
			}

			if BishopAttacks(sq, occ) != bishopRayAttacks(sq, occ) {
				t.Fatalf("bishop on %d with blockers %#x", sq, uint64(occ))
			}
		}
	}
}

func TestCanMoveInMateAndStalemate(t *testing.T) {
	for _, fen := range []string{
		"R5k1/5ppp/8/8/8/8/8/6K1 b - - 0 1", // checkmate
		"k7/2K5/1Q6/8/8/8/8/8 b - - 0 1",    // stalemate
	} {
		p := mustFEN(t, fen)

		if p.CanMove() {
			t.Fatalf("there is no legal move in %s", fen)
		}
	}
}

// AllLegalMoves takes shortcuts with pins. LegalMoves tests every move.
func TestPinShortcutMatchesFullLegalityCheck(t *testing.T) {
	for _, tc := range suiteFENs {
		p := mustFEN(t, tc.fen)

		var walk func(depth int)

		walk = func(depth int) {
			fast, slow := p.AllLegalMoves(), legalMoves(&p)

			if p.CanMove() != (len(slow) > 0) {
				t.Fatalf("CanMove = %v with %d legal moves in %s", p.CanMove(), len(slow), p.FEN())
			}

			if len(fast) != len(slow) {
				t.Fatalf("%d legal moves, want %d in %s", len(fast), len(slow), p.FEN())
			}

			for i := range fast {
				if fast[i] != slow[i] {
					t.Fatalf("move %d differs in %s", i, p.FEN())
				}
			}

			captures := map[Move]bool{}
			for _, m := range p.AppendLegalCaptures(nil) {
				captures[m] = true
			}

			for _, m := range slow {
				if want := m.Flags&(Capture|Promotion) != 0; captures[m] != want {
					t.Fatalf("%s: listed as a capture = %v, want %v in %s", moveName(m), captures[m], want, p.FEN())
				}

				delete(captures, m)
			}

			if len(captures) != 0 {
				t.Fatalf("captures that are not legal moves in %s: %v", p.FEN(), captures)
			}

			if depth == 0 {
				return
			}

			for _, m := range fast {
				undo := p.MakeMove(m)
				walk(depth - 1)
				p.UnmakeMove(m, undo)
			}
		}

		walk(2)
	}
}
