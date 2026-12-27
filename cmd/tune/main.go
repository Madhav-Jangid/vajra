// Command tune plays games for tuning the evaluation and fits the weights to them.
package main

import (
	"bufio"
	"compress/gzip"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"vajra/internal/engine"
	"vajra/internal/tune"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}

	var err error

	switch os.Args[1] {
	case "games":
		err = games(os.Args[2:])
	case "fit":
		err = fit(os.Args[2:])
	default:
		usage()
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "tune:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: tune games|fit [options]; -h after either lists them")
	os.Exit(2)
}

func games(args []string) error {
	flags := flag.NewFlagSet("games", flag.ExitOnError)
	out := flags.String("out", "games.gz", "file to write")
	seed := flags.Int64("seed", 1, "another seed plays other games")
	nodes := flags.Uint64("nodes", 5000, "nodes to search for each move")
	count := flags.Int("games", 0, "most games to play, 0 for no limit")
	duration := flags.Duration("time", time.Minute, "start no new game after this, 0 for no limit")
	keep := flags.Float64("keep", 0.25, "share of the quiet positions to keep")
	_ = flags.Parse(args)

	if *count <= 0 && *duration <= 0 {
		return fmt.Errorf("give -games or -time")
	}

	file, err := os.Create(*out)
	if err != nil {
		return err
	}
	defer file.Close()

	packed := gzip.NewWriter(file)

	played, positions, err := tune.Play(packed, tune.PlayOptions{
		Seed: *seed, Nodes: *nodes, Games: *count, Duration: *duration, Keep: *keep,
	})
	if err != nil {
		return err
	}

	if err := packed.Close(); err != nil {
		return err
	}

	fmt.Printf("%s: %d games, %d positions\n", *out, played, positions)

	return file.Close()
}

func fit(args []string) error {
	flags := flag.NewFlagSet("fit", flag.ExitOnError)
	data := flags.String("data", "*.gz", "files written by tune games")
	out := flags.String("out", "internal/engine/weights.go", "file to write")
	epochs := flags.Int("epochs", 1000, "passes over the data")
	rate := flags.Float64("rate", 2, "first step size in centipawns")
	blend := flags.Float64("blend", 0.5, "weight of the game result against the search score, 0 to 1")
	pull := flags.Float64("pull", 1e-10, "how firmly rarely used weights stay where they are")
	smooth := flags.Float64("smooth", 1e-9, "how firmly neighbouring steps of a mobility table hold together")
	_ = flags.Parse(args)

	paths, err := filepath.Glob(*data)
	if err != nil {
		return err
	}

	if len(paths) == 0 {
		return fmt.Errorf("no files match %s", *data)
	}

	parts, err := tune.Load(paths)
	if err != nil {
		return err
	}

	weights, report, err := tune.Fit(parts, engine.Weights(), tune.FitOptions{
		Epochs: *epochs, Rate: *rate, Blend: *blend, Pull: *pull, Smooth: *smooth,
		Log: func(format string, args ...any) { fmt.Printf(format, args...) },
	})
	if err != nil {
		return err
	}

	fmt.Printf("positions %d, held back %d, scale %.5f\n", report.Positions, report.Held, report.Scale)
	fmt.Printf("error      %.6f before, %.6f after\n", report.Before.Train, report.After.Train)
	fmt.Printf("held back  %.6f before, %.6f after\n", report.Before.Check, report.After.Check)

	if report.After.Check >= report.Before.Check {
		return fmt.Errorf("the new weights do not predict the games that were held back any better")
	}

	file, err := os.Create(*out)
	if err != nil {
		return err
	}
	defer file.Close()

	buffered := bufio.NewWriter(file)

	if err := engine.WriteWeights(buffered, weights); err != nil {
		return err
	}

	if err := buffered.Flush(); err != nil {
		return err
	}

	return file.Close()
}
