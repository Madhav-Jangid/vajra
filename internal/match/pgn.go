package match

import (
	"bufio"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"vajra/internal/elo"
)

// Ladder sums up games of one engine against opponents of known rating.
type Ladder struct {
	Opponents  []elo.Opponent // weakest first
	Unfinished int
	Forfeits   map[string]int // losses of the engine that were not decided on the board
}

var tagLine = regexp.MustCompile(`^\[(\w+) "(.*)"\]$`)

// ReadLadder reads PGN games. The engine is the player whose name starts with
// name. The other player's name must end in its rating, as in "Stockfish 2700".
func ReadLadder(name string, files ...io.Reader) (Ladder, error) {
	ladder := Ladder{Forfeits: map[string]int{}}
	byRating := map[int]*elo.Opponent{}

	finish := func(tags map[string]string) {
		isWhite := strings.HasPrefix(tags["White"], name)
		opponent := tags["White"]

		if isWhite {
			opponent = tags["Black"]
		} else if !strings.HasPrefix(tags["Black"], name) {
			return
		}

		fields := strings.Fields(opponent)
		if len(fields) == 0 {
			return
		}

		rating, err := strconv.Atoi(fields[len(fields)-1])
		if err != nil {
			return
		}

		o := byRating[rating]
		if o == nil {
			o = &elo.Opponent{Rating: float64(rating)}
			byRating[rating] = o
		}

		switch tags["Result"] {
		case "1/2-1/2":
			o.Draws++
		case "1-0", "0-1":
			if (tags["Result"] == "1-0") == isWhite {
				o.Wins++

				return
			}

			o.Losses++

			switch reason := tags["Termination"]; reason {
			case "", "normal", "adjudication":
			default:
				ladder.Forfeits[reason]++
			}
		default:
			ladder.Unfinished++
		}
	}

	for _, file := range files {
		tags := map[string]string{}
		scanner := bufio.NewScanner(file)
		scanner.Buffer(nil, 1<<20)

		for scanner.Scan() {
			m := tagLine.FindStringSubmatch(strings.TrimSpace(scanner.Text()))
			if m == nil {
				continue
			}

			// Event is always the first tag of a game.
			if m[1] == "Event" {
				finish(tags)

				tags = map[string]string{}
			}

			tags[m[1]] = m[2]
		}

		if err := scanner.Err(); err != nil {
			return ladder, err
		}

		finish(tags)
	}

	for _, o := range byRating {
		if o.Games() > 0 {
			ladder.Opponents = append(ladder.Opponents, *o)
		}
	}

	sort.Slice(ladder.Opponents, func(i, j int) bool { return ladder.Opponents[i].Rating < ladder.Opponents[j].Rating })

	return ladder, nil
}
