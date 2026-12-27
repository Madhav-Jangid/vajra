package tune

import (
	"io"
	"math/rand"
	"time"

	"vajra/internal/chess"
	"vajra/internal/engine"
	"vajra/internal/match"
	"vajra/internal/uci"
)

// PlayOptions says how the games for the tuner are played.
type PlayOptions struct {
	Seed     int64
	Nodes    uint64        // for each move
	Games    int           // 0 for no limit
	Duration time.Duration // no new game starts after this
	Keep     float64       // share of the usable positions to write
}

const (
	maxPlies = 400

	// A game is decided once the search has said so for a while.
	winScore, winPlies              = 1000, 6
	drawScore, drawPlies, drawAfter = 8, 12, 80
)

// Play plays games of the engine against itself and writes positions from them. It
// uses the engine's global state, so only one can run in a process.
func Play(out io.Writer, opt PlayOptions) (games, positions int, err error) {
	const batch = 50

	saved, preserve := engine.TT, engine.PreserveTT
	engine.TT, engine.PreserveTT = engine.NewTranspositionTable(8), true

	defer func() {
		engine.TT, engine.PreserveTT, engine.GameHistory = saved, preserve, nil
	}()

	rng := rand.New(rand.NewSource(opt.Seed))
	start := time.Now()

	for round := int64(0); ; round++ {
		openings, err := match.RandomOpenings(batch, opt.Seed*1_000_000+round)
		if err != nil {
			return games, positions, err
		}

		for _, opening := range openings {
			if opt.Games > 0 && games >= opt.Games || opt.Duration > 0 && time.Since(start) >= opt.Duration {
				return games, positions, nil
			}

			samples, err := playGame(opening, opt, rng)
			if err != nil {
				return games, positions, err
			}

			games++
			positions += len(samples)

			for _, s := range samples {
				if err := WriteSample(out, s); err != nil {
					return games, positions, err
				}
			}
		}
	}
}

func playGame(opening []string, opt PlayOptions, rng *rand.Rand) ([]Sample, error) {
	engine.ClearStop()
	engine.TT.Clear()

	pos, err := chess.ParseFEN(chess.StartingFEN)
	if err != nil {
		return nil, err
	}

	var (
		history []uint64
		samples []Sample

		winning, level int // plies in a row; winning is negative for Black
	)

	seen := map[string]int{pos.Key(): 1}

	advance := func(m chess.Move) {
		history = append(history, engine.HashPosition(&pos))
		pos.MakeMove(m)
		seen[pos.Key()]++
	}

	finish := func(result float64) ([]Sample, error) {
		for i := range samples {
			samples[i].Result = result
		}

		return samples, nil
	}

	for _, text := range opening {
		m, err := uci.ParseMove(&pos, text)
		if err != nil {
			return nil, err
		}

		advance(m)
	}

	for ply := len(opening); ply < maxPlies; ply++ {
		switch pos.Status(pos.SideToMove) {
		case "":
		case "checkmate":
			if pos.SideToMove == chess.White {
				return finish(0)
			}

			return finish(1)
		default:
			return finish(0.5)
		}

		if seen[pos.Key()] >= 3 {
			return finish(0.5)
		}

		score := 0
		engine.GameHistory = append([]uint64(nil), history...)
		engine.NodeLimit = opt.Nodes

		m, ok := engine.IterativeSearchWithInfo(&pos, 64, 0, func(info engine.SearchInfo) { score = info.Score })
		if !ok {
			return finish(0.5)
		}

		_, mate := engine.MateIn(score)
		quiet := m.Flags&(chess.Capture|chess.Promotion) == 0 && !pos.InCheck(pos.SideToMove)

		if pos.SideToMove == chess.Black {
			score = -score
		}

		if quiet && !mate && rng.Float64() < opt.Keep {
			samples = append(samples, Sample{FEN: pos.FEN(), Score: score})
		}

		switch {
		case score >= winScore:
			winning = max(winning, 0) + 1
		case score <= -winScore:
			winning = min(winning, 0) - 1
		default:
			winning = 0
		}

		if ply >= drawAfter && score >= -drawScore && score <= drawScore {
			level++
		} else {
			level = 0
		}

		switch {
		case winning >= winPlies:
			return finish(1)
		case winning <= -winPlies:
			return finish(0)
		case level >= drawPlies:
			return finish(0.5)
		}

		advance(m)
	}

	return finish(0.5)
}
