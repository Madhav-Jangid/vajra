// Package tune fits the evaluation weights to the results of Vajra's own games.
package tune

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"vajra/internal/chess"
	"vajra/internal/engine"
)

// Sample is a position from a game, seen from White.
type Sample struct {
	FEN    string
	Score  int     // what the search said, in centipawns
	Result float64 // how the game ended: 1, 0.5 or 0
}

// WriteSample writes one line, "fen;score;result".
func WriteSample(out io.Writer, s Sample) error {
	_, err := fmt.Fprintf(out, "%s;%d;%g\n", s.FEN, s.Score, s.Result)

	return err
}

func parseSample(line string) (Sample, error) {
	fields := strings.Split(line, ";")
	if len(fields) != 3 {
		return Sample{}, fmt.Errorf("want fen;score;result, got %q", line)
	}

	score, err := strconv.Atoi(fields[1])
	if err != nil {
		return Sample{}, err
	}

	result, err := strconv.ParseFloat(fields[2], 64)
	if err != nil {
		return Sample{}, err
	}

	return Sample{FEN: fields[0], Score: score, Result: result}, nil
}

// entry says how often a weight counts in a position.
type entry struct {
	weight uint16
	count  int16
}

// Data is a list of positions, taken apart into the weights they use.
type Data struct {
	entries []entry
	ends    []int // where the entries of each position end
	mg, eg  []float32
	offset  []float32
	score   []float32
	result  []float32
}

func (d *Data) Len() int { return len(d.ends) }

func (d *Data) of(i int) []entry {
	from := 0
	if i > 0 {
		from = d.ends[i-1]
	}

	return d.entries[from:d.ends[i]]
}

// Add appends a position. Those the engine looks up are left out.
func (d *Data) Add(p *chess.Position, score int, result float64) {
	var trace engine.Trace

	if !engine.TraceEvaluate(p, &trace) {
		return
	}

	for w, n := range trace.Counts {
		if n != 0 {
			d.entries = append(d.entries, entry{uint16(w), int16(n)})
		}
	}

	d.ends = append(d.ends, len(d.entries))
	d.mg = append(d.mg, float32(trace.MG))
	d.eg = append(d.eg, float32(trace.EG))
	d.offset = append(d.offset, float32(trace.Offset))
	d.score = append(d.score, float32(score))
	d.result = append(d.result, float32(result))
}

func (d *Data) read(in io.Reader) error {
	lines := bufio.NewScanner(in)

	for lines.Scan() {
		s, err := parseSample(lines.Text())
		if err != nil {
			return err
		}

		p, err := chess.ParseFEN(s.FEN)
		if err != nil {
			return fmt.Errorf("%q: %w", s.FEN, err)
		}

		d.Add(&p, s.Score, s.Result)
	}

	return lines.Err()
}

func loadFile(path string) (*Data, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	in, err := gzip.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	d := &Data{}

	if err := d.read(in); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return d, nil
}

// Load reads the files of Play, one part of the data for each.
func Load(paths []string) ([]*Data, error) {
	parts := make([]*Data, len(paths))
	errs := make([]error, len(paths))
	slots := make(chan struct{}, runtime.NumCPU())

	var wg sync.WaitGroup

	for i, path := range paths {
		wg.Add(1)

		go func(i int, path string) {
			defer wg.Done()

			slots <- struct{}{}
			parts[i], errs[i] = loadFile(path)
			<-slots
		}(i, path)
	}

	wg.Wait()

	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}

	return parts, nil
}
