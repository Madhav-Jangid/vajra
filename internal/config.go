package internal

import "time"

const (
	Depth = 64 // high enough that the time limit ends the search
)

var (
	MaxTimeLimit    = 5 * time.Second
	UseMoveOrdering = true
)
