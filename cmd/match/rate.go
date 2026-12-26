package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"vajra/internal/elo"
	"vajra/internal/match"
)

// rate prints one rating from PGN files, as Markdown for the workflow summary.
func rate(pattern string) error {
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}

	var files []io.Reader

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		files = append(files, bytes.NewReader(data))
	}

	ladder, err := match.ReadLadder("Vajra", files...)
	if err != nil {
		return err
	}

	if len(ladder.Opponents) == 0 {
		return fmt.Errorf("no finished games in %d files matching %q", len(paths), pattern)
	}

	rating, margin := elo.Rate(ladder.Opponents)
	games := 0

	fmt.Println("| Opponent | Games | Won | Drawn | Lost | Score | Rating from this level |")
	fmt.Println("| --- | --- | --- | --- | --- | --- | --- |")

	for _, o := range ladder.Opponents {
		level, spread := elo.Rate([]elo.Opponent{o})
		games += o.Games()

		fmt.Printf("| Stockfish %.0f | %d | %d | %d | %d | %.1f%% | %.0f ± %.0f |\n",
			o.Rating, o.Games(), o.Wins, o.Draws, o.Losses, 100*elo.Score(o.Wins, o.Draws, o.Losses), level, spread)
	}

	fmt.Printf("\n**Vajra: %.0f ± %.0f Elo** (95%% margin, %d games)\n", rating, margin, games)

	if ladder.Unfinished > 0 {
		fmt.Printf("\n%d unfinished games were left out.\n", ladder.Unfinished)
	}

	for reason, n := range ladder.Forfeits {
		fmt.Printf("\nVajra lost %d games by %s.\n", n, reason)
	}

	return nil
}
