package chess

type Bitboard uint64

type PieceBoards struct {
	WhitePawns   Bitboard
	WhiteKnights Bitboard
	WhiteBishops Bitboard
	WhiteRooks   Bitboard
	WhiteQueens  Bitboard
	WhiteKing    Bitboard

	BlackPawns   Bitboard
	BlackKnights Bitboard
	BlackBishops Bitboard
	BlackRooks   Bitboard
	BlackQueens  Bitboard
	BlackKing    Bitboard

	// Kept in step by SetPiece and ClearSquare. Always change the board through
	// those two methods.
	squares [64]PieceType
	sides   [2]Bitboard
	key     uint64
}

func (b *PieceBoards) Occupied() Bitboard { return b.sides[Black] | b.sides[White] }

// TypeAt returns the piece on a square from 0 to 63.
func (b *PieceBoards) TypeAt(square int) PieceType { return b.squares[square&63] }

type PieceType uint8
type Color uint8

const (
	Empty PieceType = iota
	WhiteKing
	BlackKing
	WhiteQueen
	BlackQueen
	WhiteRook
	BlackRook
	WhiteKnight
	BlackKnight
	WhiteBishop
	BlackBishop
	WhitePawn
	BlackPawn
)

const (
	Black Color = iota
	White
)

type Piece struct {
	Face  string
	Type  PieceType
	Color Color
}

var PieceTypeMap = map[string]PieceType{
	".": Empty,
	"K": WhiteKing,
	"k": BlackKing,
	"Q": WhiteQueen,
	"q": BlackQueen,
	"R": WhiteRook,
	"r": BlackRook,
	"N": WhiteKnight,
	"n": BlackKnight,
	"B": WhiteBishop,
	"b": BlackBishop,
	"P": WhitePawn,
	"p": BlackPawn,
}

func (b *PieceBoards) bitboard(piece PieceType) *Bitboard {
	switch piece {
	case WhiteKing:
		return &b.WhiteKing
	case BlackKing:
		return &b.BlackKing
	case WhiteQueen:
		return &b.WhiteQueens
	case BlackQueen:
		return &b.BlackQueens
	case WhiteRook:
		return &b.WhiteRooks
	case BlackRook:
		return &b.BlackRooks
	case WhiteKnight:
		return &b.WhiteKnights
	case BlackKnight:
		return &b.BlackKnights
	case WhiteBishop:
		return &b.WhiteBishops
	case BlackBishop:
		return &b.BlackBishops
	case WhitePawn:
		return &b.WhitePawns
	case BlackPawn:
		return &b.BlackPawns
	}

	return nil
}

// ClearSquare removes whatever stands on a square.
func (b *PieceBoards) ClearSquare(square int) {
	if square < 0 || square >= 64 || b.squares[square] == Empty {
		return
	}

	b.toggle(b.squares[square], square)
	b.squares[square] = Empty
}

// SetPiece puts a piece on a square, replacing anything already there.
func (b *PieceBoards) SetPiece(piece PieceType, square int) {
	if square < 0 || square >= 64 || piece == Empty || piece > BlackPawn {
		return
	}

	b.ClearSquare(square)
	b.toggle(piece, square)
	b.squares[square] = piece
}

func (b *PieceBoards) toggle(piece PieceType, square int) {
	mask := Bitboard(1) << uint(square)

	*b.bitboard(piece) ^= mask
	b.sides[piece&1] ^= mask
	b.key ^= zobristPiece[piece][square]
}

var pieceFaces = [13]string{".", "K", "k", "Q", "q", "R", "r", "N", "n", "B", "b", "P", "p"}

func (b *PieceBoards) PieceAt(square int) Piece {
	pieceType := b.squares[square]

	return Piece{
		Face:  pieceFaces[pieceType],
		Type:  pieceType,
		Color: GetColor(pieceType),
	}
}

func (b *PieceBoards) Side(color Color) Bitboard { return b.sides[color&1] }

// GetColor relies on white pieces having odd numbers. Empty counts as Black.
func GetColor(pieceType PieceType) Color { return Color(pieceType & 1) }

func (b *PieceBoards) IsSquareOccupied(square int) bool {
	if square < 0 || square >= 64 {
		return false
	}
	return b.Occupied()&(Bitboard(1)<<square) != 0
}

func (b *PieceBoards) IsSquareAttacked(square int, by Color) bool {
	if square < 0 || square >= 64 {
		return false
	}

	occ := b.Occupied()

	if by == White {
		return pawnAttackers[White][square]&b.WhitePawns != 0 ||
			knightAttacks[square]&b.WhiteKnights != 0 ||
			kingAttacks[square]&b.WhiteKing != 0 ||
			BishopAttacks(square, occ)&(b.WhiteBishops|b.WhiteQueens) != 0 ||
			RookAttacks(square, occ)&(b.WhiteRooks|b.WhiteQueens) != 0
	}

	return pawnAttackers[Black][square]&b.BlackPawns != 0 ||
		knightAttacks[square]&b.BlackKnights != 0 ||
		kingAttacks[square]&b.BlackKing != 0 ||
		BishopAttacks(square, occ)&(b.BlackBishops|b.BlackQueens) != 0 ||
		RookAttacks(square, occ)&(b.BlackRooks|b.BlackQueens) != 0
}

func (b *PieceBoards) ApplyMove(move Move) {
	from := move.From
	to := move.To

	piece := b.squares[from]
	target := b.squares[to]

	if piece == Empty {
		return
	}

	white := GetColor(piece) == White
	isPawn := isPawn(piece)
	isKing := piece == WhiteKing || piece == BlackKing

	if isPawn && move.Flags&EnPassant != 0 && target == Empty {
		if white {
			b.ClearSquare(to - 8)
		} else {
			b.ClearSquare(to + 8)
		}
	}

	b.ClearSquare(from)

	placed := piece

	if isPawn && (to/8 == 7 || to/8 == 0) {
		switch {
		case move.Promotion != Empty:
			placed = move.Promotion
		case white:
			placed = WhiteQueen
		default:
			placed = BlackQueen
		}
	}

	b.SetPiece(placed, to)

	if isKing && move.Flags&(KingCastle|QueenCastle) != 0 {
		rookFrom := from + 3
		rookTo := from + 1

		if to < from {
			rookFrom = from - 4
			rookTo = from - 1
		}

		rook := WhiteRook
		if !white {
			rook = BlackRook
		}

		b.ClearSquare(rookFrom)
		b.SetPiece(rook, rookTo)
	}
}
