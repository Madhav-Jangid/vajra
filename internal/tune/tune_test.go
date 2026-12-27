package tune

import (
	"bytes"
	"compress/gzip"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"vajra/internal/chess"
	"vajra/internal/engine"
)

func TestPlayWritesWhatLoadReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "games.gz")

	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	out := gzip.NewWriter(file)

	games, positions, err := Play(out, PlayOptions{Seed: 3, Nodes: 200, Games: 2, Keep: 1})
	if err != nil {
		t.Fatal(err)
	}

	if err := out.Close(); err != nil {
		t.Fatal(err)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	if games != 2 || positions < 20 {
		t.Fatalf("%d games with %d positions", games, positions)
	}

	parts, err := Load([]string{path})
	if err != nil {
		t.Fatal(err)
	}

	// King and pawn endings are left out.
	if n := parts[0].Len(); n == 0 || n > positions {
		t.Fatalf("read %d of %d positions", n, positions)
	}
}

func TestSampleRoundTrip(t *testing.T) {
	want := Sample{FEN: chess.StartingFEN, Score: -35, Result: 0.5}

	var line bytes.Buffer

	if err := WriteSample(&line, want); err != nil {
		t.Fatal(err)
	}

	got, err := parseSample(string(bytes.TrimSpace(line.Bytes())))
	if err != nil || got != want {
		t.Fatalf("got %+v, %v", got, err)
	}

	for _, bad := range []string{"", "a;b", "a;x;1", "a;1;x"} {
		if _, err := parseSample(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// Results that follow another set of weights must pull the weights towards that set.
func TestFitLearnsOtherWeights(t *testing.T) {
	start := engine.Weights()

	var hidden values

	for i := range start {
		hidden[i] = [2]float64{float64(start[i][0]), float64(start[i][1])}
	}

	const knight = 1

	hidden[knight][0] += 80
	hidden[knight][1] += 80

	rng := rand.New(rand.NewSource(5))
	data := &Data{}

	for data.Len() < 25_000 {
		p, err := chess.ParseFEN(chess.StartingFEN)
		if err != nil {
			t.Fatal(err)
		}

		for ply := 0; ply < 150; ply++ {
			moves := p.AllLegalMoves()
			if len(moves) == 0 {
				break
			}

			p.MakeMove(moves[rng.Intn(len(moves))])
			data.Add(&p, 0, 0)
		}
	}

	for i := range data.result {
		score := data.eval(i, &hidden)
		data.score[i] = float32(score)
		data.result[i] = float32(sigmoid(0.004 * score))
	}

	got, report, err := Fit([]*Data{data}, start, FitOptions{Epochs: 150, Rate: 3, Blend: 0.5})
	if err != nil {
		t.Fatal(err)
	}

	if report.After.Check > report.Before.Check/4 {
		t.Fatalf("held back error went from %.6f to %.6f", report.Before.Check, report.After.Check)
	}

	if got[knight][0] <= start[knight][0]+10 {
		t.Fatalf("the knight is worth %v, started at %v and should be 80 more", got[knight], start[knight])
	}
}
