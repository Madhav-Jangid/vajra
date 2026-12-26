package match

import (
	"os"
	"reflect"
	"testing"
	"time"

	"vajra/internal/uci"
)

// The test binary doubles as a UCI engine, so real processes can be tested.
func TestMain(m *testing.M) {
	if os.Getenv("VAJRA_TEST_ENGINE") == "1" {
		uci.New(os.Stdin, os.Stdout).Run()

		return
	}

	os.Exit(m.Run())
}

func TestExternalMatchPlaysPairs(t *testing.T) {
	t.Setenv("VAJRA_TEST_ENGINE", "1")

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	reports := 0
	m := External{
		PathA: self, PathB: self,
		Base: 300 * time.Millisecond, Inc: 10 * time.Millisecond,
		Options:     []string{"Hash=1", "Move Overhead=5"},
		Openings:    Openings[:2],
		Concurrency: 2, MaxPlies: 40,
		Report: func(ExternalResult) { reports++ },
	}

	result, err := m.Run()
	if err != nil {
		t.Fatal(err)
	}

	if result.Games() != 4 || result.Pairs.Total() != 2 || reports != 2 {
		t.Fatalf("got %+v with %d reports, want 4 games in 2 pairs", result, reports)
	}
}

func TestExternalMatchReportsAMissingEngine(t *testing.T) {
	m := External{PathA: "no-such-engine", PathB: "no-such-engine", Openings: Openings[:1], MaxPlies: 10}

	if _, err := m.Run(); err == nil {
		t.Fatal("a missing engine must be an error")
	}
}

func TestPointsFollowTheColour(t *testing.T) {
	var r ExternalResult

	r.add(WhiteWins, WhiteWins, false) // A is White and wins
	r.add(WhiteWins, BlackWins, true)  // A is Black and loses on time
	r.add(Draw, WhiteWins, false)

	if r.Wins != 1 || r.Losses != 1 || r.Draws != 1 || r.TimeLost != [2]int{1, 0} {
		t.Fatalf("got %+v", r)
	}
}

func TestScoreOf(t *testing.T) {
	for line, want := range map[string]int{
		"info depth 5 score cp -31 nodes 10": -31,
		"info score mate 3 depth 5":          100000,
		"info score mate -2":                 -100000,
	} {
		if got, ok := scoreOf(line); !ok || got != want {
			t.Fatalf("%q gave %d, %v", line, got, ok)
		}
	}

	if _, ok := scoreOf("info string hello"); ok {
		t.Fatal("a line without a score must be ignored")
	}
}

func TestRandomOpeningsAreReproducible(t *testing.T) {
	a, err := RandomOpenings(10, 7)
	if err != nil {
		t.Fatal(err)
	}

	b, _ := RandomOpenings(10, 7)
	c, _ := RandomOpenings(10, 8)

	if len(a) != 10 || !reflect.DeepEqual(a, b) || reflect.DeepEqual(a, c) {
		t.Fatal("the seed must decide the openings")
	}
}
