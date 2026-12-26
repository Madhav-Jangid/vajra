package chess

import "math/bits"

func (p *Position) LegalMoves(square int) Moves {
	return p.AppendLegalMoves(nil, square)
}

func (p *Position) AppendLegalMoves(dst Moves, square int) Moves {
	if square < 0 || square >= 64 {
		return dst
	}

	piece := p.Board.PieceAt(square)
	if piece.Type == Empty {
		return dst
	}

	var buf [64]Move

	for _, move := range p.appendMoves(buf[:0], square) {
		undo := p.MakeMove(move)

		if !p.InCheck(piece.Color) {
			dst = append(dst, move)
		}

		p.UnmakeMove(move, undo)
	}

	return dst
}

func (p *Position) pinnedPieces(color Color, kingSq int) Bitboard {
	if kingSq < 0 || kingSq >= 64 {
		return 0
	}

	b := &p.Board
	enemyRQ, enemyBQ := b.BlackRooks|b.BlackQueens, b.BlackBishops|b.BlackQueens

	if color == Black {
		enemyRQ, enemyBQ = b.WhiteRooks|b.WhiteQueens, b.WhiteBishops|b.WhiteQueens
	}

	occ := b.Occupied()
	pinned := Bitboard(0)

	// Sliders that would attack the king on an empty board pin a piece when it
	// is the only one in between.
	snipers := RookAttacks(kingSq, 0)&enemyRQ | BishopAttacks(kingSq, 0)&enemyBQ

	for ; snipers != 0; snipers &= snipers - 1 {
		blockers := between[kingSq][bits.TrailingZeros64(uint64(snipers))] & occ

		if blockers != 0 && blockers&(blockers-1) == 0 {
			pinned |= blockers & b.Side(color)
		}
	}

	return pinned
}

func (p *Position) AllLegalMoves() Moves {
	return p.AppendAllLegalMoves(make(Moves, 0, 48))
}

// AppendAllLegalMoves adds every legal move to moves, so a caller can reuse memory.
func (p *Position) AppendAllLegalMoves(moves Moves) Moves {
	return p.appendLegal(moves, false)
}

// AppendLegalCaptures adds the legal captures and promotions to moves.
func (p *Position) AppendLegalCaptures(moves Moves) Moves {
	return p.appendLegal(moves, true)
}

func (p *Position) appendLegal(moves Moves, capturesOnly bool) Moves {
	b := &p.Board
	side := p.SideToMove
	ownOcc := b.Side(side)

	kingSq := p.kingSquare(side)
	inCheck := kingSq >= 0 && b.IsSquareAttacked(kingSq, opponent(side))
	var pinned Bitboard
	if !inCheck {
		pinned = p.pinnedPieces(side, kingSq)
	}

	for bb := uint64(ownOcc); bb != 0; bb &= bb - 1 {
		sq := bits.TrailingZeros64(bb)
		start := len(moves)
		if capturesOnly {
			moves = p.appendCaptures(moves, sq)
		} else {
			moves = p.appendMoves(moves, sq)
		}

		if len(moves) == start {
			continue
		}

		needCheck := inCheck || sq == kingSq || (pinned&(Bitboard(1)<<uint(sq))) != 0
		if !needCheck && (p.EnPassant < 0 || !isPawn(b.squares[sq])) {
			continue
		}

		// Test the doubtful moves and close the gaps left by illegal ones.
		kept := moves[:start]
		for _, move := range moves[start:] {
			if needCheck || move.Flags&EnPassant != 0 {
				undo := p.MakeMove(move)
				legal := !p.InCheck(side)
				p.UnmakeMove(move, undo)

				if !legal {
					continue
				}
			}
			kept = append(kept, move)
		}
		moves = kept
	}
	return moves
}

// CanMove reports whether the side to move has a legal move. It stops at the
// first one, so it is much cheaper than listing them all.
func (p *Position) CanMove() bool {
	side := p.SideToMove

	var buf [32]Move

	for bb := uint64(p.Board.Side(side)); bb != 0; bb &= bb - 1 {
		for _, move := range p.appendMoves(buf[:0], bits.TrailingZeros64(bb)) {
			undo := p.MakeMove(move)
			legal := !p.InCheck(side)
			p.UnmakeMove(move, undo)

			if legal {
				return true
			}
		}
	}

	return false
}

func (p *Position) PlayMove(from, to int, promo PieceType) bool {
	if from < 0 || from >= 64 || to < 0 || to >= 64 {
		return false
	}
	piece := p.Board.PieceAt(from)
	if piece.Type == Empty || piece.Color != p.SideToMove {
		return false
	}
	for _, m := range p.LegalMoves(from) {
		if m.To != to {
			continue
		}
		if m.Flags&Promotion != 0 {
			want := promo
			if want == Empty {
				want = WhiteQueen
				if piece.Color == Black {
					want = BlackQueen
				}
			}
			if m.Promotion != want {
				continue
			}
		}
		p.MakeMove(m)
		return true
	}
	return false
}
