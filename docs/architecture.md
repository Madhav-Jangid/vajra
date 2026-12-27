# Architecture

Vajra is a small chess engine written in Go with no dependencies outside the standard library. This page explains how the pieces fit together and what each search and evaluation technique does.

```
                 +------------------+
  chess GUI ---> |  cmd/uci         |  UCI binary: `vajra`
                 +--------+---------+
                          |
  browser ---> cmd/server |   (WebSocket game server for the web UI)
                          v
                 +------------------+
                 |  internal/uci    |  protocol, time management, bench
                 +--------+---------+
                          v
                 +------------------+      +----------------+
                 |  internal/engine |----->| internal/book  |  opening book
                 |  search, eval    |      +----------------+
                 +--------+---------+
                          v
                 +------------------+
                 |  internal/chess  |  board, move generation, rules
                 +------------------+
```

## Packages

| Package | Responsibility |
| --- | --- |
| `internal/chess` | Board representation, FEN, move generation, make/unmake, check, checkmate, stalemate and draw rules, and standard algebraic notation. |
| `internal/engine` | Search, evaluation, transposition table, endgame bitbase, multi-threading. |
| `internal/uci` | The UCI protocol, command parsing, time management, the `bench` command. |
| `internal/book` | Opening book loading and move selection. |
| `internal/elo`, `internal/match` | Self-play matches and Elo estimation, used by `cmd/match`. |
| `internal/utils` | Board and move helpers for the terminal game. |
| `cmd/uci` | The engine executable. |
| `cmd/server` | HTTP and WebSocket server behind the web UI. |
| `cmd/chess` | A terminal game against the engine. |
| `cmd/match` | Self-play strength benchmark. |
| `cmd/tune`, `internal/tune` | Plays games for tuning the evaluation and fits its weights to them. |

Dependencies point one way: `uci` and `book` use `engine`, `engine` uses `chess`. Nothing in `chess` knows about search.

## Board and move generation (`internal/chess`)

The position is twelve bitboards, one per piece type and colour, with `a1 = 0` and `h8 = 63`. The board also keeps a 64-square piece array, the occupied squares of each side and the piece part of the Zobrist hash. `SetPiece` and `ClearSquare` keep them all in step, so the board must only be changed through those two methods. A `Position` also carries the side to move, castling rights, the en passant square and the move clocks.

- **Attacks.** Knight, king and pawn attacks come from precomputed tables. Sliding pieces use magic bitboards: one multiplication and one table lookup per piece. `IsSquareAttacked` combines these and never walks the board square by square.
- **Move generation.** Moves are generated per piece in pseudo-legal form into a reusable buffer, then filtered for legality.
- **Legality without make/unmake.** `AllLegalMoves` finds pinned pieces once. When the side to move is not in check, moves by pieces that are neither pinned nor the king need no test, except en passant, which is always verified. Everything else is checked by making the move and testing the king.
- **Make and unmake.** `MakeMove` returns an `Undo` record with the captured piece, castling rights, en passant square and clocks. `UnmakeMove` restores a position exactly. The colour of a castling rook or an en passant pawn is taken from the moved piece, so unmaking a move for the side that is not to move is also safe.

Correctness is held by perft: the standard positions (start, Kiwipete and the other Chess Programming Wiki positions) are tested to fixed depths against known node counts, with per-move divide tests for the start position and Kiwipete.

## Search (`internal/engine`)

The search is a negamax alpha-beta search driven by iterative deepening. Scores are in centipawns from the side to move's point of view. A mate is `100000` minus the distance to mate in plies.

| Technique | What it does here |
| --- | --- |
| Iterative deepening | Searches depth 1, 2, 3 and so on. Each completed depth feeds the next one its best move. A search can stop at any moment and still return the best move so far. |
| Aspiration windows | From depth 4, searches a narrow window around the previous score (25 centipawns) and widens it on a fail high or low. |
| Principal variation search | The first move gets a full window. Later moves are searched with a zero-width window and re-searched only if they beat alpha. |
| Transposition table | 64 MB by default. Stores score, bound type, depth and best move in 16 bytes, four entries to a bucket. Entries survive from move to move and carry an age, and the shallowest and oldest are replaced first. Positions that differ only in the halfmove clock share an entry until the clock reaches 60. |
| Null-move pruning | At depth 3 and above, when the side to move has at least two non-pawn pieces and is not in check, passes the move with a reduction of 2 (3 from depth 6). |
| Reverse futility pruning | At depth 3 and below, returns early when the static evaluation is more than 120 centipawns per remaining depth above beta. |
| Late move reductions | The first four moves are searched at full depth. Later quiet moves that do not give check are searched shallower, by more the deeper the search and the later the move, and by less if the move has a good history. They are verified at full depth if they look promising. |
| Pruning near the leaves | Outside the principal variation, skips moves that are very unlikely to help: late quiet moves up to depth 4, quiet moves when the static evaluation is far below alpha up to depth 6, and moves that lose too much material by static exchange evaluation. Moves that give check are never skipped. |
| Internal iterative reduction | From depth 5, searches one ply shallower when the transposition table has no best move for the position. |
| Quiescence search | Resolves captures and promotions at the horizon, with stand-pat, delta pruning (200 centipawns) and static exchange evaluation to skip losing captures. A side in check searches every legal answer instead. Results go through the transposition table. |
| Draw detection | Repetition (using the game history sent by the GUI), the fifty-move rule and insufficient material. |

Reverse futility, null-move pruning, late move reductions, internal iterative reduction, the pruning near the leaves and the quiescence pruning are controlled by one switch (`UseLMR`). The tests switch it off wherever they need an exact, unpruned score to compare against.

### Move ordering

Moves are tried in this order:

1. The best move from the transposition table.
2. Captures and promotions that do not lose material, by victim value minus attacker value (most valuable victim, least valuable attacker), adjusted by how well the same capture did before.
3. Killer moves: two quiet moves per ply that recently caused a beta cutoff.
4. The countermove: the quiet move that last refuted the opponent's previous move.
5. Quiet moves by history score, which rises when a move causes a cutoff and falls when it was tried in vain before the one that did (capped so history never outranks a strong capture).
6. Captures that lose material by static exchange evaluation.

The next move is selected only when it is needed, because most nodes are cut off after a few moves.

### Multi-threaded search

Threads use Lazy SMP. Each helper thread runs its own iterative deepening on a private copy of the position, with its own killer and history tables and its own repetition path. The helpers share only the transposition table, which works without locks: each entry stores its key XORed with its data, so an entry half written by another thread reads as a miss. They start at different depths so they explore different parts of the tree. The main thread alone decides the move and prints the `info` lines. Node counts with more than one thread vary from run to run, which is expected with Lazy SMP. Single-threaded search is fully deterministic.

### Stopping a search

`RequestStop` sets an atomic flag that every node checks, so a search ends within microseconds and returns the best move found so far. The clock is read once every 1,024 nodes. The UCI `stop` command, a time limit and a node limit all end the search this way.

## Evaluation (`internal/engine`)

`Evaluate` returns a score in centipawns from White's point of view. The game phase (from the minor pieces, rooks and queens left) blends a middlegame and an endgame value for several terms.

| Term | Notes |
| --- | --- |
| Material | A value for each piece. The search uses its own fixed values for exchanges. |
| Piece-square tables | One table per piece. |
| Pawn structure | Doubled, isolated and backward pawns, and pawns that guard each other or stand side by side, by rank. |
| Passed pawns | By rank, with corrections for a blocked pawn and for the distance of both kings. |
| Pieces | Bishop pair, rooks on open files, half-open files and the seventh rank, knights and bishops on outposts. |
| Mobility | A table per piece, indexed by the number of squares it can reach that no enemy pawn guards. |
| Threats | Pieces attacked by a pawn, more so with nowhere safe to go, by a less valuable piece, or without protection. |
| King safety | Pawn shield and open files near the king, a king that has left its back ranks, enemy pieces that reach the squares around the king, and checks they can give safely. |
| Mop-up | In won endgames, rewards driving the losing king to a corner and bringing the winning king closer. |

Every weight has a middlegame and an endgame value in one table, `weights.go`. The evaluation is a sum of weights times counts, so `cmd/tune` can ask for the counts of a position (`TraceEvaluate`) and fit the weights to game results. The endgame value is scaled down when each side has one bishop, on opposite colours, and only pawns beside it.

### King and pawn against king

When the board holds only two kings and one pawn, `Evaluate` does not use the terms above. It looks the position up in a bitbase that says exactly whether the pawn side wins or the game is drawn. The bitbase is built the first time it is needed, by retrograde analysis over all 196,608 positions, using the same method as other open chess engines. The tests check the table against the real move generator.

## Opening book (`internal/book`)

A plain text file with one game line per row, each a sequence of moves in UCI notation. Positions reached by different move orders share an entry. Each book move is weighted by the number of lines that play it, and one is picked at random in proportion. The UCI layer plays a book move instantly, and only for searches that have a limit. See [UCI](uci.md#opening-book) for the options.

## UCI layer (`internal/uci`)

The command loop reads lines, parses them into commands and runs them. A search runs on its own goroutine so `stop`, `isready` and `quit` are answered while it works. A `go` with a limit finishes before the next `position` or `go` is handled. An infinite search waits for `stop` before it reports `bestmove`, as the protocol requires.

Time management gives each move about one thirtieth of the time left (or the time left divided by `movestogo`) plus three quarters of the increment, minus a configurable move overhead, and never more than the time left. That is a target: see [time management](uci.md#time-management) for when the engine thinks longer or stops early.
