package chess

import "math/rand"

var (
	zobristPiece  [13][64]uint64
	zobristSide   uint64
	zobristCastle [16]uint64
	zobristEP     [65]uint64
)

func init() {
	r := rand.New(rand.NewSource(0x123456789ABCDEF))

	for piece := range zobristPiece {
		for square := range zobristPiece[piece] {
			zobristPiece[piece][square] = r.Uint64()
		}
	}

	zobristSide = r.Uint64()

	for i := range zobristCastle {
		zobristCastle[i] = r.Uint64()
	}

	for i := range zobristEP {
		zobristEP[i] = r.Uint64()
	}
}

// Hash returns the Zobrist hash of the position. The board keeps the piece part
// up to date as pieces move, so this only adds the side, castling and en passant.
func (p *Position) Hash() uint64 {
	hash := p.Board.key ^ zobristCastle[p.CastlingRights&15]

	if p.SideToMove == Black {
		hash ^= zobristSide
	}

	if p.EnPassant >= 0 && p.EnPassant < 64 {
		return hash ^ zobristEP[p.EnPassant]
	}

	return hash ^ zobristEP[64]
}
