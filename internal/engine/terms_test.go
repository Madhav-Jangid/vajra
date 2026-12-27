package engine

import (
	"bytes"
	"math"
	"math/rand"
	"os"
	"strings"
	"testing"

	"vajra/internal/chess"
)

// randomPositions plays random moves and returns every position on the way.
func randomPositions(t *testing.T, games, plies int) []chess.Position {
	t.Helper()

	rng := rand.New(rand.NewSource(7))

	var list []chess.Position

	for g := 0; g < games; g++ {
		p, err := chess.ParseFEN(chess.StartingFEN)
		if err != nil {
			t.Fatal(err)
		}

		for i := 0; i < plies; i++ {
			moves := p.AllLegalMoves()
			if len(moves) == 0 {
				break
			}

			p.MakeMove(moves[rng.Intn(len(moves))])
			list = append(list, p)
		}
	}

	return list
}

// The tuner only knows the counts, so they must add up to what the engine plays with.
func TestTraceReproducesTheEvaluation(t *testing.T) {
	positions := randomPositions(t, 40, 200)

	for _, fen := range []string{
		"4kb2/2p5/8/3P4/8/8/8/2B1K3 w - - 0 1", // bishops of opposite colours
		"8/8/8/3k4/8/8/8/R3K3 w - - 0 1",       // mop-up
		"r1bq1rk1/ppp2ppp/8/6NQ/8/8/PPP2PPP/R1B2RK1 w - - 0 1",
	} {
		p, err := chess.ParseFEN(fen)
		if err != nil {
			t.Fatal(err)
		}

		positions = append(positions, p)
	}

	var trace Trace

	for i := range positions {
		p := &positions[i]

		if !TraceEvaluate(p, &trace) {
			continue
		}

		sum := trace.Offset

		for w, n := range trace.Counts {
			sum += float64(n) * (trace.MG*float64(weights[w].mg) + trace.EG*float64(weights[w].eg))
		}

		// Each of the eight parts is rounded on its own.
		if got := float64(Evaluate(p)); math.Abs(got-sum) > 8 {
			t.Fatalf("%s: Evaluate %.0f, but the counts give %.2f", p.FEN(), got, sum)
		}
	}
}

func TestEvaluateIsSymmetricInRandomPositions(t *testing.T) {
	for _, p := range randomPositions(t, 40, 200) {
		placement := strings.Fields(p.FEN())[0]
		white := evalFEN(t, placement+" w - - 0 1")
		black := evalFEN(t, mirrorPlacement(placement)+" w - - 0 1")

		if white != -black {
			t.Fatalf("%s: %d, mirrored %d", placement, white, black)
		}
	}
}

func TestWeightGroupsCoverTheTable(t *testing.T) {
	total := 0

	for _, g := range weightGroups {
		total += g.size
	}

	if total != NumWeights {
		t.Fatalf("the groups hold %d weights, the table %d", total, NumWeights)
	}
}

// WriteWeights must produce the file that is checked in, or tuning would reshuffle it.
func TestWriteWeightsMatchesTheSource(t *testing.T) {
	source, err := os.ReadFile("weights.go")
	if err != nil {
		t.Fatal(err)
	}

	var got bytes.Buffer

	if err := WriteWeights(&got, Weights()); err != nil {
		t.Fatal(err)
	}

	if want := strings.ReplaceAll(string(source), "\r\n", "\n"); got.String() != want {
		t.Fatal("weights.go differs from what WriteWeights writes")
	}
}

// countsFEN is how often each weight counts. Some terms may be worth nothing, so a
// score does not show that they work.
func countsFEN(t *testing.T, fen string) [NumWeights]int {
	t.Helper()

	p, err := chess.ParseFEN(fen)
	if err != nil {
		t.Fatal(err)
	}

	var trace Trace

	if !TraceEvaluate(&p, &trace) {
		t.Fatalf("%s is looked up, not evaluated", fen)
	}

	return trace.Counts
}

func TestTermsAreCounted(t *testing.T) {
	tests := []struct {
		name, fen string
		weight    int
		want      int
	}{
		{"pawn that can still advance", "4k3/8/8/8/2P5/3P4/8/4K3 w - - 0 1", wBackward, 0},
		{"backward pawn", "4k3/8/8/4p3/2P5/3P4/8/4K3 w - - 0 1", wBackward, 1},
		{"pawns side by side", "4k3/8/8/8/2PP4/8/8/4K3 w - - 0 1", wConnected + 3, 2},
		{"guarded pawn", "4k3/8/8/3P4/2P5/8/8/4K3 w - - 0 1", wConnected + 4, 1},
		{"blocked passed pawn", "4k3/8/3n4/3P4/8/8/8/4K3 w - - 0 1", wPassedBlocked + 4, 1},
		{"black blocked passed pawn", "4k3/8/8/8/3p4/3N4/8/4K3 w - - 0 1", wPassedBlocked + 4, -1},
		{"own king near its passed pawn", "4k3/8/8/3P4/8/2N5/8/4K3 w - - 0 1", wPassedOwnKing + 4, 5},
		{"enemy king near a passed pawn", "4k3/8/8/3P4/8/2N5/8/4K3 w - - 0 1", wPassedEnemyKing + 4, 2},
		{"knight outpost", "4k3/8/8/3N4/2P5/8/8/4K3 w - - 0 1", wOutpost, 1},
		{"outpost a pawn can attack", "4k3/4p3/8/3N4/2P5/8/8/4K3 w - - 0 1", wOutpost, 0},
		{"minor attacks queen", "4k3/8/4q3/8/3N4/8/8/4K3 w - - 0 1", wMinorOnQueen, 1},
		{"rook attacks queen", "4k3/8/3q4/8/3R4/8/8/4K3 w - - 0 1", wRookOnQueen, 1},
		{"undefended piece", "4k3/8/8/8/3n4/8/8/3RK3 w - - 0 1", wHanging, 1},
		{"defended piece", "4k3/8/8/2p5/3n4/8/8/3RK3 w - - 0 1", wHanging, 0},
		{"safe rook check on Black", "4k3/8/8/8/8/8/8/R5K1 w - - 0 1", wSafeCheck + 2, -1},
	}

	for _, tc := range tests {
		if got := countsFEN(t, tc.fen)[tc.weight]; got != tc.want {
			t.Errorf("%s: counted %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestFollowsOnCoversTheMobilityTables(t *testing.T) {
	steps := 0

	for w := 0; w < NumWeights; w++ {
		if FollowsOn(w) {
			steps++
		}
	}

	if steps != 8+13+14+27 {
		t.Fatalf("%d steps", steps)
	}

	if FollowsOn(wMobility) || !FollowsOn(wMobility+8) || FollowsOn(wMobility+9) || FollowsOn(wMobility+mobilityRange) {
		t.Fatal("a table starts at no squares and ends at the most its piece can reach")
	}
}
