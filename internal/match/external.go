package match

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"vajra/internal/chess"
	"vajra/internal/elo"
	"vajra/internal/engine"
	"vajra/internal/uci"
)

// External describes a match between two UCI programs with real clocks.
type External struct {
	PathA, PathB string
	Base, Inc    time.Duration
	Options      []string // "Name=Value", sent to both engines
	Openings     [][]string
	Concurrency  int
	MaxPlies     int

	// The match ends early once the evidence for Elo1 over Elo0, or the other
	// way round, is strong enough. Equal values switch this off.
	Elo0, Elo1 float64

	Report func(ExternalResult)
}

type ExternalResult struct {
	Tally
	Pairs    elo.Pairs
	TimeLost [2]int // games lost on time by A and by B
	LLR      float64
	Verdict  int      // 1 when Elo1 was accepted, -1 when Elo0 was, 0 when undecided
	Stalls   []string // reports on engines that went silent, each a loss on time
}

const (
	startTimeout = 10 * time.Second
	timeMargin   = 50 * time.Millisecond // process and pipe delays are not the engine's fault

	resignScore, resignPlies = 700, 6
	drawScore, drawPlies     = 10, 16
	drawFromPly              = 80

	minPairsForVerdict = 20
)

// silenceLimit is how long past its clock an engine may stay silent before it is
// treated as stuck.
var silenceLimit = 5 * time.Second

type process struct {
	cmd   *exec.Cmd
	in    io.WriteCloser
	lines chan string

	stall string // what a silent engine was doing; it must be restarted
}

func startProcess(path string, options []string) (*process, error) {
	cmd := exec.Command(path)

	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}

	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	p := &process{cmd: cmd, in: in, lines: make(chan string, 256)}

	go func() {
		defer close(p.lines)

		scanner := bufio.NewScanner(out)
		for scanner.Scan() {
			p.lines <- strings.TrimSpace(scanner.Text())
		}
	}()

	p.send("uci")

	if _, err := p.await("uciok", startTimeout, nil); err != nil {
		p.close()

		return nil, fmt.Errorf("%s: %w", path, err)
	}

	for _, o := range options {
		name, value, _ := strings.Cut(o, "=")
		p.send("setoption name " + name + " value " + value)
	}

	return p, nil
}

func (p *process) send(line string) { fmt.Fprintln(p.in, line) }

// await reads until a line starts with prefix. Other lines go to onLine.
func (p *process) await(prefix string, timeout time.Duration, onLine func(string)) (string, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case line, ok := <-p.lines:
			if !ok {
				return "", errors.New("engine closed its output")
			}

			if strings.HasPrefix(line, prefix) {
				return line, nil
			}

			if onLine != nil {
				onLine(line)
			}
		case <-timer.C:
			return "", fmt.Errorf("no %q within %v", prefix, timeout)
		}
	}
}

// diagnose asks a silent engine whether it still reads commands and whether its
// search still reacts to stop.
func (p *process) diagnose() string {
	var report strings.Builder

	for _, probe := range [][2]string{{"isready", "readyok"}, {"stop", "bestmove"}} {
		p.send(probe[0])

		line, err := p.await(probe[1], 2*time.Second, func(s string) { report.WriteString("  " + s + "\n") })
		if err != nil {
			line = err.Error()
		}

		fmt.Fprintf(&report, "%s: %s\n", probe[0], line)
	}

	return report.String()
}

func (p *process) newGame() error {
	p.send("ucinewgame")
	p.send("isready")

	_, err := p.await("readyok", startTimeout, nil)

	return err
}

func (p *process) close() {
	p.send("quit")
	p.in.Close()

	done := make(chan struct{})

	go func() {
		for range p.lines {
		}

		p.cmd.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		p.cmd.Process.Kill()
		<-done
	}
}

// scoreOf reads "score cp N" or "score mate N" from an info line.
func scoreOf(line string) (int, bool) {
	fields := strings.Fields(line)

	for i := 0; i+2 < len(fields); i++ {
		if fields[i] != "score" {
			continue
		}

		n, err := strconv.Atoi(fields[i+2])
		if err != nil {
			return 0, false
		}

		if fields[i+1] == "mate" {
			if n > 0 {
				return engine.MateScore, true
			}

			return -engine.MateScore, true
		}

		return n, fields[i+1] == "cp"
	}

	return 0, false
}

func winFor(c chess.Color) Outcome {
	if c == chess.White {
		return WhiteWins
	}

	return BlackWins
}

// playExternal plays one game. timeLoss reports that it ended on the clock.
func playExternal(white, black *process, opening []string, m *External) (result Outcome, timeLoss bool, err error) {
	pos, err := chess.ParseFEN(chess.StartingFEN)
	if err != nil {
		return Draw, false, err
	}

	if err := errors.Join(white.newGame(), black.newGame()); err != nil {
		return Draw, false, err
	}

	seen := map[uint64]int{pos.Hash(): 1}
	moves := make([]string, 0, 200)

	play := func(text string) error {
		move, err := uci.ParseMove(&pos, text)
		if err != nil {
			return err
		}

		pos.MakeMove(move)

		moves = append(moves, text)
		seen[pos.Hash()]++

		return nil
	}

	for _, text := range opening {
		if err := play(text); err != nil {
			return Draw, false, fmt.Errorf("opening: %w", err)
		}
	}

	clocks := map[chess.Color]time.Duration{chess.White: m.Base, chess.Black: m.Base}
	winning, level := 0, 0 // plies in a row; the sign of winning is the side

	for len(moves) < m.MaxPlies {
		side := pos.SideToMove
		opponent := chess.White - side

		switch pos.Status(side) {
		case "checkmate":
			return winFor(opponent), false, nil
		case "":
		default:
			return Draw, false, nil
		}

		if seen[pos.Hash()] >= 3 {
			return Draw, false, nil
		}

		p := white
		if side == chess.Black {
			p = black
		}

		score, scored := 0, false

		p.send("position startpos moves " + strings.Join(moves, " "))
		start := time.Now()
		p.send(fmt.Sprintf("go wtime %d btime %d winc %d binc %d",
			clocks[chess.White].Milliseconds(), clocks[chess.Black].Milliseconds(),
			m.Inc.Milliseconds(), m.Inc.Milliseconds()))

		line, err := p.await("bestmove", clocks[side]+silenceLimit, func(s string) {
			if n, ok := scoreOf(s); ok {
				score, scored = n, true
			}
		})
		if err != nil {
			p.stall = fmt.Sprintf("%s: %v with %v left, after %s\n%s", p.cmd.Path, err, clocks[side], strings.Join(moves, " "), p.diagnose())

			return winFor(opponent), true, nil
		}

		clocks[side] -= time.Since(start)
		if clocks[side] < -timeMargin {
			return winFor(opponent), true, nil
		}

		clocks[side] = max(clocks[side], time.Millisecond) + m.Inc

		fields := strings.Fields(line)
		if len(fields) < 2 {
			return Draw, false, fmt.Errorf("%s: %q", p.cmd.Path, line)
		}

		if err := play(fields[1]); err != nil {
			return Draw, false, fmt.Errorf("%s after %s: %w", p.cmd.Path, strings.Join(moves, " "), err)
		}

		// Stop games both engines agree about.
		if side == chess.Black {
			score = -score
		}

		switch {
		case scored && score >= resignScore:
			winning = max(winning, 0) + 1
		case scored && score <= -resignScore:
			winning = min(winning, 0) - 1
		default:
			winning = 0
		}

		if scored && score >= -drawScore && score <= drawScore {
			level++
		} else {
			level = 0
		}

		switch {
		case winning >= resignPlies:
			return WhiteWins, false, nil
		case winning <= -resignPlies:
			return BlackWins, false, nil
		case level >= drawPlies && len(moves) >= drawFromPly:
			return Draw, false, nil
		}
	}

	return Draw, false, nil
}

// Run plays every opening with both colours until the list or the test ends.
func (m *External) Run() (ExternalResult, error) {
	var (
		result   ExternalResult
		firstErr error
		next     int
		stop     bool
		mu       sync.Mutex
		wg       sync.WaitGroup
	)

	fail := func(err error) {
		mu.Lock()
		defer mu.Unlock()

		stop = true

		if firstErr == nil {
			firstErr = err
		}
	}

	worker := func() {
		defer wg.Done()

		a, err := startProcess(m.PathA, m.Options)
		if err != nil {
			fail(err)

			return
		}
		defer func() { a.close() }()

		b, err := startProcess(m.PathB, m.Options)
		if err != nil {
			fail(err)

			return
		}
		defer func() { b.close() }()

		// restart replaces an engine that went silent and keeps the report.
		restart := func(p **process, path string) error {
			if (*p).stall == "" {
				return nil
			}

			mu.Lock()
			result.Stalls = append(result.Stalls, (*p).stall)
			mu.Unlock()

			fresh, err := startProcess(path, m.Options)
			if err != nil {
				return err
			}

			(*p).close()
			*p = fresh

			return nil
		}

		for {
			mu.Lock()
			if stop || next >= len(m.Openings) {
				mu.Unlock()

				return
			}
			opening := m.Openings[next]
			next++
			mu.Unlock()

			first, firstTime, err := playExternal(a, b, opening, m)
			if err != nil {
				fail(err)

				return
			}

			if err := errors.Join(restart(&a, m.PathA), restart(&b, m.PathB)); err != nil {
				fail(err)

				return
			}

			second, secondTime, err := playExternal(b, a, opening, m)
			if err != nil {
				fail(err)

				return
			}

			if err := errors.Join(restart(&a, m.PathA), restart(&b, m.PathB)); err != nil {
				fail(err)

				return
			}

			mu.Lock()
			result.add(first, WhiteWins, firstTime)
			result.add(second, BlackWins, secondTime)
			result.Pairs[points(first, WhiteWins)+points(second, BlackWins)]++

			if m.Elo0 != m.Elo1 {
				result.judge(m.Elo0, m.Elo1)
				stop = stop || result.Verdict != 0
			}

			if m.Report != nil {
				m.Report(result)
			}
			mu.Unlock()
		}
	}

	for i := 0; i < max(m.Concurrency, 1); i++ {
		wg.Add(1)

		go worker()
	}

	wg.Wait()

	return result, firstErr
}

// judge updates the test. The first verdict stands: games still being played
// when it falls must not turn it back into "undecided".
func (r *ExternalResult) judge(elo0, elo1 float64) {
	r.LLR = r.Pairs.LLR(elo0, elo1)

	if r.Verdict != 0 || r.Pairs.Total() < minPairsForVerdict || math.Abs(r.LLR) < elo.SPRTBound {
		return
	}

	r.Verdict = 1
	if r.LLR < 0 {
		r.Verdict = -1
	}
}

// points scores a game for A in half points.
func points(got, winForA Outcome) int {
	switch got {
	case Draw:
		return 1
	case winForA:
		return 2
	}

	return 0
}

func (r *ExternalResult) add(got, winForA Outcome, timeLoss bool) {
	switch points(got, winForA) {
	case 1:
		r.Draws++
	case 2:
		r.Wins++

		if timeLoss {
			r.TimeLost[1]++
		}
	default:
		r.Losses++

		if timeLoss {
			r.TimeLost[0]++
		}
	}
}

// RandomOpenings extends the built-in openings with random moves and keeps the
// lines a short search calls playable. The same seed gives the same list.
func RandomOpenings(n int, seed int64) ([][]string, error) {
	const (
		extraPlies = 4
		maxScore   = 90
		depth      = 5
	)

	// A small table that is wiped between positions keeps this quick and repeatable.
	saved := engine.TT
	engine.TT = engine.NewTranspositionTable(1)

	defer func() { engine.TT = saved }()

	rng := rand.New(rand.NewSource(seed))
	used := map[uint64]bool{}
	list := make([][]string, 0, n)

	for tries := 0; len(list) < n; tries++ {
		if tries > 100*n+1000 {
			return nil, fmt.Errorf("found only %d of %d openings", len(list), n)
		}

		line := append([]string(nil), Openings[rng.Intn(len(Openings))]...)

		pos, err := chess.ParseFEN(chess.StartingFEN)
		if err != nil {
			return nil, err
		}

		for _, text := range line {
			move, err := uci.ParseMove(&pos, text)
			if err != nil {
				return nil, err
			}

			pos.MakeMove(move)
		}

		for i := 0; i < extraPlies; i++ {
			moves := pos.AllLegalMoves()
			if len(moves) == 0 {
				break
			}

			move := moves[rng.Intn(len(moves))]
			line = append(line, uci.FormatMove(move))
			pos.MakeMove(move)
		}

		if used[pos.Hash()] || !pos.CanMove() {
			continue
		}

		used[pos.Hash()] = true
		score := 0

		engine.IterativeSearchWithInfo(&pos, depth, 0, func(info engine.SearchInfo) { score = info.Score })

		if score >= -maxScore && score <= maxScore {
			list = append(list, line)
		}
	}

	return list, nil
}
