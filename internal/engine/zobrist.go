package engine

import "vajra/internal/chess"

func HashPosition(p *chess.Position) uint64 { return p.Hash() }
