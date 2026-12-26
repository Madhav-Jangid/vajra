package engine

import (
	"testing"

	"vajra/internal/chess"
)

func TestPickerOrder(t *testing.T) {
	reset(t)

	// White can win a queen with the pawn, lose a queen for a guarded pawn, or play quietly.
	p, err := chess.ParseFEN("4k3/2p5/3p4/q7/1P6/3Q4/P7/4K3 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}

	find := func(from, to string) chess.Move {
		for _, m := range allMoves(&p) {
			if m.From == sq(from) && m.To == sq(to) {
				return m
			}
		}

		t.Fatalf("%s%s is not legal", from, to)

		return chess.Move{}
	}

	state := &SearchState{}
	table, good, bad := find("e1", "e2"), find("b4", "a5"), find("d3", "d6")
	killer, counter, known := find("a2", "a3"), find("e1", "f1"), find("d3", "d5")
	prev := chess.Move{From: sq("a8"), To: sq("a5"), Piece: chess.BlackQueen}

	state.killers.store(4, killer)
	state.setPlayed(4, prev)
	state.storeCountermove(4, counter)
	state.history.update(chess.White, known, 5)

	moves := allMoves(&p)
	picker := state.pickMoves(&p, append([]chess.Move(nil), moves...), table, 4)

	var got []chess.Move

	for {
		m, more := picker.pick()
		if !more {
			break
		}

		got = append(got, m)
	}

	if len(got) != len(moves) {
		t.Fatalf("picked %d moves of %d", len(got), len(moves))
	}

	for i, want := range []chess.Move{table, good, killer, counter, known} {
		if got[i] != want {
			t.Fatalf("move %d is %s%s, want %s%s", i, SquareName(got[i].From), SquareName(got[i].To), SquareName(want.From), SquareName(want.To))
		}
	}

	if got[len(got)-1] != bad {
		t.Fatal("a capture that loses material must come last")
	}

	seen := map[chess.Move]bool{}
	for _, m := range got {
		if seen[m] {
			t.Fatal("a move was handed out twice")
		}

		seen[m] = true
	}
}
