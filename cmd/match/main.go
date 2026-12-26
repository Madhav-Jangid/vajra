package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"vajra/internal/chess"
	"vajra/internal/elo"
	"vajra/internal/engine"
	"vajra/internal/match"
	"vajra/internal/uci"
)

func player(name string, depth int, lmr, pvs, history, killers bool) match.Player {
	return match.Player{
		Name:  name,
		Depth: depth,
		Setup: func() {
			engine.UseLMR, engine.UsePVS, engine.UseHistory, engine.UseKillers = lmr, pvs, history, killers
		},
	}
}

// writeOpenings saves generated openings as positions, for other match programs.
func writeOpenings(path string, n int, seed int64) error {
	openings, err := match.RandomOpenings(n, seed)
	if err != nil {
		return err
	}

	var out strings.Builder

	for _, line := range openings {
		pos, err := chess.ParseFEN(chess.StartingFEN)
		if err != nil {
			return err
		}

		for _, text := range line {
			move, err := uci.ParseMove(&pos, text)
			if err != nil {
				return err
			}

			pos.MakeMove(move)
		}

		// EPD is a FEN without the two move counters.
		out.WriteString(strings.Join(strings.Fields(pos.FEN())[:4], " ") + "\n")
	}

	return os.WriteFile(path, []byte(out.String()), 0o644)
}

// external plays two engine programs against each other with clocks.
func external(m match.External, tc string, pairs int, seed int64, sprt string) error {
	var base, inc float64
	if _, err := fmt.Sscanf(tc, "%f+%f", &base, &inc); err != nil || base <= 0 || inc < 0 {
		return fmt.Errorf("-tc must look like 8+0.08 (seconds + increment), got %q", tc)
	}

	m.Base = time.Duration(base * float64(time.Second))
	m.Inc = time.Duration(inc * float64(time.Second))

	if sprt != "" {
		if _, err := fmt.Sscanf(sprt, "%f,%f", &m.Elo0, &m.Elo1); err != nil || m.Elo0 >= m.Elo1 {
			return fmt.Errorf("-sprt must look like 0,5, got %q", sprt)
		}
	}

	openings, err := match.RandomOpenings(pairs, seed)
	if err != nil {
		return err
	}

	m.Openings = openings

	show := func(r match.ExternalResult) {
		diff, margin := r.Pairs.Estimate()
		fmt.Printf("games %d: +%d =%d -%d  elo %+.1f +/- %.1f  llr %.2f  pairs %v  time losses %d/%d\n",
			r.Games(), r.Wins, r.Draws, r.Losses, diff, margin, r.LLR, r.Pairs, r.TimeLost[0], r.TimeLost[1])
	}

	m.Report = func(r match.ExternalResult) {
		if r.Pairs.Total()%25 == 0 {
			show(r)
		}
	}

	r, err := m.Run()
	if err != nil {
		return err
	}

	for _, stall := range r.Stalls {
		fmt.Println("engine went silent:", stall)
	}

	fmt.Println("final")
	show(r)

	if sprt != "" {
		switch {
		case r.Verdict > 0:
			fmt.Println("verdict: A is better, accept")
		case r.Verdict < 0:
			fmt.Println("verdict: no gain, reject")
		default:
			fmt.Println("verdict: undecided, more games needed")
		}
	}

	return nil
}

func main() {
	engineA := flag.String("engine-a", "", "UCI program for player A; with -engine-b, plays the two programs with clocks")
	engineB := flag.String("engine-b", "", "UCI program for player B")
	tc := flag.String("tc", "8+0.08", "time control in seconds + increment")
	rounds := flag.Int("pairs", 500, "most game pairs to play between two programs")
	concurrency := flag.Int("concurrency", 1, "games played at the same time")
	seed := flag.Int64("seed", 1, "seed for the generated openings")
	sprt := flag.String("sprt", "", "stop early once Elo is shown to be nearer the second value than the first, e.g. 0,5")
	options := flag.String("options", "Hash=16,Move Overhead=10", "UCI options for both programs")
	pairs := flag.Int("openings", len(match.Openings), "number of openings, each played with both colours")
	maxPlies := flag.Int("max-plies", 160, "games longer than this are drawn")
	anchor := flag.Float64("anchor", 0, "known rating of player B, to print an estimated rating for player A")
	minScore := flag.Float64("min-score", 0, "exit with status 3 when player A scores below this fraction")

	depthA := flag.Int("depth-a", 4, "search depth of player A")
	depthB := flag.Int("depth-b", 3, "search depth of player B")
	lmrA := flag.Bool("lmr-a", true, "late move reductions for player A")
	lmrB := flag.Bool("lmr-b", true, "late move reductions for player B")
	pvsA := flag.Bool("pvs-a", true, "principal variation search for player A")
	pvsB := flag.Bool("pvs-b", true, "principal variation search for player B")
	historyA := flag.Bool("history-a", true, "history heuristic for player A")
	historyB := flag.Bool("history-b", true, "history heuristic for player B")
	killersA := flag.Bool("killers-a", true, "killer moves for player A")
	killersB := flag.Bool("killers-b", true, "killer moves for player B")

	openingsOut := flag.String("write-openings", "", "write -pairs generated openings to this EPD file and exit")

	ratePGN := flag.String("rate", "", "print Vajra's rating from the PGN files matching this pattern and exit")

	flag.Parse()

	if *ratePGN != "" {
		if err := rate(*ratePGN); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		return
	}

	if *openingsOut != "" {
		if err := writeOpenings(*openingsOut, *rounds, *seed); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		return
	}
	if *engineA != "" || *engineB != "" {
		m := match.External{
			PathA: *engineA, PathB: *engineB,
			Options: strings.Split(*options, ","), Concurrency: *concurrency, MaxPlies: 400,
		}

		if err := external(m, *tc, *rounds, *seed, *sprt); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		return
	}

	if *pairs < 1 || *pairs > len(match.Openings) {
		fmt.Fprintf(os.Stderr, "openings must be from 1 to %d\n", len(match.Openings))
		os.Exit(2)
	}

	a := player("A", *depthA, *lmrA, *pvsA, *historyA, *killersA)
	b := player("B", *depthB, *lmrB, *pvsB, *historyB, *killersB)

	tally, err := match.Run(a, b, match.Openings[:*pairs], *maxPlies)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	diff, margin := elo.Estimate(tally.Wins, tally.Draws, tally.Losses)

	fmt.Printf("games %d: +%d =%d -%d\n", tally.Games(), tally.Wins, tally.Draws, tally.Losses)
	fmt.Printf("score %.1f%%\n", 100*elo.Score(tally.Wins, tally.Draws, tally.Losses))
	fmt.Printf("elo difference %+.0f +/- %.0f\n", diff, margin)
	fmt.Printf("likelihood of superiority %.1f%%\n", 100*elo.LikelihoodOfSuperiority(tally.Wins, tally.Losses))

	if *anchor != 0 && !math.IsInf(diff, 0) {
		fmt.Printf("estimated rating %.0f\n", elo.Rating(*anchor, diff))
	}

	if elo.Score(tally.Wins, tally.Draws, tally.Losses) < *minScore {
		os.Exit(3)
	}
}
