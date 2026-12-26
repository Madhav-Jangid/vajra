package match

import (
	"reflect"
	"strings"
	"testing"

	"vajra/internal/elo"
)

func pgnGame(white, black, result, termination string) string {
	game := "[Event \"?\"]\n[Site \"?\"]\n[White \"" + white + "\"]\n[Black \"" + black + "\"]\n[Result \"" + result + "\"]\n"
	if termination != "" {
		game += "[Termination \"" + termination + "\"]\n"
	}

	return game + "\n1. e4 {+0.31/12 1.2s} e5 {-0.20/11 1.1s} " + result + "\n\n"
}

func TestReadLadder(t *testing.T) {
	first := pgnGame("Vajra abc", "Stockfish 2700", "1-0", "") +
		pgnGame("Stockfish 2700", "Vajra abc", "1-0", "time forfeit") +
		pgnGame("Vajra abc", "Stockfish 2700", "1/2-1/2", "adjudication") +
		pgnGame("Vajra abc", "Stockfish 2700", "*", "unterminated")
	second := pgnGame("Stockfish 2600", "Vajra abc", "0-1", "time forfeit") +
		pgnGame("Other", "Stockfish 2600", "1-0", "")

	// Windows line ends must not matter.
	got, err := ReadLadder("Vajra", strings.NewReader(first), strings.NewReader(strings.ReplaceAll(second, "\n", "\r\n")))
	if err != nil {
		t.Fatal(err)
	}

	want := []elo.Opponent{{Rating: 2600, Wins: 1}, {Rating: 2700, Wins: 1, Draws: 1, Losses: 1}}

	if !reflect.DeepEqual(got.Opponents, want) {
		t.Fatalf("got %+v, want %+v", got.Opponents, want)
	}

	if got.Unfinished != 1 || got.Forfeits["time forfeit"] != 1 || len(got.Forfeits) != 1 {
		t.Fatalf("unfinished %d, forfeits %v", got.Unfinished, got.Forfeits)
	}
}
