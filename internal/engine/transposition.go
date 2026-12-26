package engine

import (
	"math/bits"
	"sync/atomic"

	"vajra/internal/chess"
)

type TTFlag uint8

const (
	TTExact TTFlag = iota
	TTLowerBound
	TTUpperBound
)

// TTEntry is an unpacked table entry.
type TTEntry struct {
	Key      uint64
	Depth    int
	Score    int
	Flag     TTFlag
	BestMove chess.Move
}

// ttSlot stores an entry in two words without a lock. check is the key XORed
// with the data, so a slot half written by another thread fails to match any
// key and reads as a miss.
type ttSlot struct {
	check atomic.Uint64
	data  atomic.Uint64
}

const (
	ttBucketSize = 4 // 64 bytes, one cache line
	ttMaxAge     = 63
	ttMaxDepth   = 255
	ttMaxScore   = 1<<17 - 1

	// How many plies of depth an entry loses per search since it was written,
	// when choosing which one to replace.
	ttAgePenalty = 4

	// A new result for the same position may be this much shallower and still
	// replace the old one.
	ttDepthSlack = 3
)

type ttBucket [ttBucketSize]ttSlot

// TranspositionTable is safe for concurrent Probe, Store and HashFull. Clear
// and NewSearch must not run during a search.
type TranspositionTable struct {
	buckets []ttBucket
	age     uint64 // 1 to ttMaxAge, so a used slot never has zero data
}

func NewTranspositionTable(sizeMB int) *TranspositionTable {
	const bucketBytes = ttBucketSize * 16

	return &TranspositionTable{
		buckets: make([]ttBucket, max(sizeMB, 1)*1024*1024/bucketBytes),
		age:     1,
	}
}

// Clear forgets everything.
func (tt *TranspositionTable) Clear() {
	if tt == nil {
		return
	}

	clear(tt.buckets)
	tt.age = 1
}

// NewSearch keeps the entries but marks them as older than what follows.
func (tt *TranspositionTable) NewSearch() {
	if tt != nil {
		tt.age = tt.age%ttMaxAge + 1
	}
}

func (tt *TranspositionTable) bucket(key uint64) *ttBucket {
	i, _ := bits.Mul64(key, uint64(len(tt.buckets)))

	return &tt.buckets[i]
}

// The data word, from the lowest bit: age 6, flag 2, depth 8, score 18, then the
// move: from 6, to 6, flags 6, piece 4, captured 4, promotion 4.
func packEntry(age uint64, depth, score int, flag TTFlag, m chess.Move) uint64 {
	depth = min(max(depth, 0), ttMaxDepth)
	score = min(max(score, -ttMaxScore), ttMaxScore)

	return age | uint64(flag)<<6 | uint64(depth)<<8 | uint64(score+ttMaxScore)<<16 |
		uint64(m.From&63)<<34 | uint64(m.To&63)<<40 | uint64(m.Flags&63)<<46 |
		uint64(m.Piece)<<52 | uint64(m.Captured)<<56 | uint64(m.Promotion)<<60
}

func slotAge(data uint64) uint64 { return data & 63 }
func slotDepth(data uint64) int  { return int(data >> 8 & 255) }

func unpackEntry(key, data uint64) TTEntry {
	return TTEntry{
		Key:   key,
		Depth: slotDepth(data),
		Score: int(data>>16&(1<<18-1)) - ttMaxScore,
		Flag:  TTFlag(data >> 6 & 3),
		BestMove: chess.Move{
			From:      int(data >> 34 & 63),
			To:        int(data >> 40 & 63),
			Flags:     chess.MoveFlags(data >> 46 & 63),
			Piece:     chess.PieceType(data >> 52 & 15),
			Captured:  chess.PieceType(data >> 56 & 15),
			Promotion: chess.PieceType(data >> 60 & 15),
		},
	}
}

func (tt *TranspositionTable) Probe(key uint64) (TTEntry, bool) {
	if tt == nil || len(tt.buckets) == 0 {
		return TTEntry{}, false
	}

	bucket := tt.bucket(key)

	for i := range bucket {
		data := bucket[i].data.Load()

		if data != 0 && bucket[i].check.Load()^data == key {
			return unpackEntry(key, data), true
		}
	}

	return TTEntry{}, false
}

func (tt *TranspositionTable) Store(
	key uint64,
	depth int,
	score int,
	flag TTFlag,
	bestMove chess.Move,
) {
	if tt == nil || len(tt.buckets) == 0 {
		return
	}

	bucket := tt.bucket(key)
	victim := &bucket[0]
	lowest := int(^uint(0) >> 1)

	for i := range bucket {
		slot := &bucket[i]
		data := slot.data.Load()

		if data == 0 {
			victim, lowest = slot, -ttMaxDepth*ttAgePenalty

			continue
		}

		if slot.check.Load()^data == key {
			if slotAge(data) == tt.age && slotDepth(data) >= depth+ttDepthSlack {
				return
			}

			if bestMove.From == bestMove.To {
				bestMove = unpackEntry(key, data).BestMove
			}

			victim = slot

			break
		}

		age := int((tt.age + ttMaxAge - slotAge(data)) % ttMaxAge)

		if worth := slotDepth(data) - ttAgePenalty*age; worth < lowest {
			victim, lowest = slot, worth
		}
	}

	data := packEntry(tt.age, depth, score, flag, bestMove)

	victim.data.Store(data)
	victim.check.Store(key ^ data)
}

// HashFull estimates how much of the table this search has filled, in permille.
func (tt *TranspositionTable) HashFull() int {
	if tt == nil || len(tt.buckets) == 0 {
		return 0
	}

	sample := min(len(tt.buckets), 250)
	used := 0

	for i := range tt.buckets[:sample] {
		for j := range tt.buckets[i] {
			if data := tt.buckets[i][j].data.Load(); data != 0 && slotAge(data) == tt.age {
				used++
			}
		}
	}

	return used * 1000 / (sample * ttBucketSize)
}
