package game

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/shuwudow/NeuroBox/internal/neurohost"
)

const (
	moveTime    = 10 * time.Second // then the game moves for them
	shownBoards = 6                // spectators see this many matches
	empty       = '.'
	won         = "won"
	lost        = "lost"
	draw        = "draw"
)

// match is one game of tic tac toe. Player 0 is X and starts.
type match struct {
	players [2]*Player
	board   [9]byte
	next    int
	winner  int // -1: nobody (yet)
	over    bool
	moveBy  time.Time
	botAt   time.Time
	leaveAt time.Time // the players look at the final board until then
}

func newMatch(x, o *Player) *match {
	m := &match{players: [2]*Player{x, o}, winner: -1}
	copy(m.board[:], strings.Repeat(string(empty), 9))
	return m
}

var lines = [][3]int{{0, 1, 2}, {3, 4, 5}, {6, 7, 8}, {0, 3, 6}, {1, 4, 7}, {2, 5, 8}, {0, 4, 8}, {2, 4, 6}}

// place puts the next player's mark in a free cell.
func (m *match) place(cell int) {
	mark := "XO"[m.next]
	m.board[cell] = mark
	for _, l := range lines {
		if m.board[l[0]] == mark && m.board[l[1]] == mark && m.board[l[2]] == mark {
			m.over, m.winner = true, m.next
		}
	}
	m.over = m.over || !slices.Contains(m.board[:], empty)
	m.next = 1 - m.next
}

func (m *match) randomCell() int {
	for _, i := range rand.Perm(9) {
		if m.board[i] == empty {
			return i
		}
	}
	return -1
}

func (m *match) result(seat int) string {
	switch m.winner {
	case -1:
		return draw
	case seat:
		return won
	}
	return lost
}

type matchFace struct {
	Name  string `json:"name"`
	Emoji string `json:"emoji"`
}

type matchView struct {
	X      matchFace `json:"x"`
	O      matchFace `json:"o"`
	Board  string    `json:"board"`
	Next   int       `json:"next"`
	Over   bool      `json:"over"`
	Winner int       `json:"winner"`
}

// ownMatch is what a player sees of their own match.
type ownMatch struct {
	matchView
	Seat   int   `json:"seat"`
	Yours  bool  `json:"yours"` // it is your move
	LeftMS int64 `json:"leftMs"`
}

func (m *match) view() matchView {
	face := func(p *Player) matchFace { return matchFace{p.Name, p.Emoji} }
	return matchView{face(m.players[0]), face(m.players[1]), string(m.board[:]), m.next, m.over, m.winner}
}

type duelData struct {
	Boards []matchView `json:"boards"`
	Left   int         `json:"left"` // matches still going
	Odd    *matchFace  `json:"odd,omitempty"`
}

// duelView must be called with mu held.
func (g *Game) duelView(odd *Player) duelData {
	d := duelData{Boards: []matchView{}}
	for i, m := range g.matches {
		if i < shownBoards {
			d.Boards = append(d.Boards, m.view())
		}
		if !m.over {
			d.Left++
		}
	}
	if odd != nil {
		d.Odd = &matchFace{odd.Name, odd.Emoji}
	}
	return d
}

// matchOf must be called with mu held.
func (g *Game) matchOf(p *Player) (m *match, seat int) {
	for _, m := range g.matches {
		if i := slices.Index(m.players[:], p); i >= 0 {
			return m, i
		}
	}
	return nil, 0
}

func (g *Game) duelGame(ctx context.Context) {
	g.intro(ctx, "tictactoe")

	g.mu.Lock()
	players := g.alive()
	rand.Shuffle(len(players), func(i, j int) { players[i], players[j] = players[j], players[i] })
	var odd *Player
	if len(players)%2 == 1 {
		odd, players = players[0], players[1:]
	}
	g.matches = nil
	for i := 0; i < len(players); i += 2 {
		m := newMatch(players[i], players[i+1])
		g.startMove(m)
		g.matches = append(g.matches, m)
	}
	data := g.duelView(odd)
	g.mu.Unlock()

	g.setPhase("play", 0, data, players, func(p *Player, raw json.RawMessage) (any, error) {
		var cell int
		if json.Unmarshal(raw, &cell) != nil || cell < 0 || cell > 8 {
			return nil, errors.New("Pick one of the nine squares.")
		}
		m, seat := g.matchOf(p)
		if m == nil || m.over || m.next != seat {
			return nil, errors.New("Wait for your turn.")
		}
		if m.board[cell] != empty {
			return nil, errors.New("That square is taken.")
		}
		m.place(cell)
		g.startMove(m)
		g.data = g.duelView(odd)
		return nil, nil
	})
	g.runMatches(ctx, odd)

	var losers []*Player
	g.mu.Lock()
	g.accept = nil
	if odd != nil {
		odd.tag = ""
	}
	for _, m := range g.matches {
		for seat, p := range m.players {
			p.tag = map[string]string{won: "WIN", lost: "LOSS", draw: "DRAW"}[m.result(seat)]
			if m.result(seat) == lost && !p.invincible() {
				losers = append(losers, p)
			}
		}
	}
	starters := len(g.alive())
	g.matches = nil
	g.mu.Unlock()

	g.buzz(ctx, losers)
	out := losers
	if odd != nil && !odd.invincible() && len(losers) > 0 && g.vote(ctx, losers, odd) {
		g.buzz(ctx, []*Player{odd})
		out = append(out, odd)
	}
	g.coinflips(ctx, starters, out)
}

// startMove resets the clocks for the next move. mu must be held.
func (g *Game) startMove(m *match) {
	now := time.Now()
	m.moveBy = now.Add(g.scale(moveTime))
	m.botAt = now.Add(g.scale(600*time.Millisecond + rand.N(1200*time.Millisecond)))
	m.leaveAt = now.Add(g.scale(2500 * time.Millisecond))
}

// rushBots makes every bot move now, up to the next move of a person. It
// reports whether any bot could move. mu must be held.
func (g *Game) rushBots() bool {
	moved := false
	for _, m := range g.matches {
		for !m.over && m.players[m.next].Bot {
			m.place(m.randomCell())
			g.startMove(m)
			moved = true
		}
		if m.players[0].Bot && m.players[1].Bot {
			m.leaveAt = time.Time{}
		}
	}
	return moved
}

// runMatches moves for bots and sleepy players until every match is over.
func (g *Game) runMatches(ctx context.Context, odd *Player) {
	tick := time.NewTicker(max(time.Millisecond, g.scale(100*time.Millisecond)))
	defer tick.Stop()
	for {
		skipped := false
		select {
		case <-ctx.Done():
			return
		case <-g.skip:
			skipped = true
		case <-tick.C:
		}

		g.mu.Lock()
		now, busy, moved := time.Now(), false, false
		if skipped {
			moved = g.rushBots()
			skipped = !moved // only people are left to move: unfinished matches are draws
		}
		for _, m := range g.matches {
			if !m.over {
				for seat, p := range m.players {
					if !slices.Contains(g.players, p) { // kicked by the host
						m.over, m.winner, moved = true, 1-seat, true
						g.startMove(m)
					}
				}
			}
			if !m.over && (now.After(m.moveBy) || m.players[m.next].Bot && now.After(m.botAt)) {
				m.place(m.randomCell())
				g.startMove(m)
				moved = true
			}
			if m.over && now.After(m.leaveAt) {
				for seat, p := range m.players {
					if p.choice == nil {
						p.choice, moved = m.result(seat), true
					}
				}
			} else {
				busy = true
			}
		}
		if moved {
			g.data = g.duelView(odd)
			g.changed()
		}
		g.mu.Unlock()
		if !busy || skipped {
			return
		}
	}
}

type voteData struct {
	Name    string `json:"name"`
	Emoji   string `json:"emoji"`
	Stay    int    `json:"stay"`
	Out     int    `json:"out"`
	Tied    bool   `json:"tied"`
	ByNeuro bool   `json:"byNeuro"`
	Verdict string `json:"verdict,omitempty"`
}

// vote lets the losers decide about the player who had no opponent. Neuro has
// the last word on a tie. It reports whether the player is out.
func (g *Game) vote(ctx context.Context, losers []*Player, odd *Player) bool {
	g.mu.Lock()
	g.game, g.says = "vote", ""
	g.mu.Unlock()
	data := voteData{Name: odd.Name, Emoji: odd.Emoji}
	g.collect(ctx, losers, 15*time.Second, data, acceptVote, func() any { return []string{"stay", "out"}[rand.N(2)] })

	g.mu.Lock()
	for _, p := range losers {
		switch p.choice {
		case "stay":
			data.Stay++
		case "out":
			data.Out++
		}
	}
	g.mu.Unlock()
	switch {
	case data.Stay > data.Out:
		data.Verdict = "stay"
	case data.Out > data.Stay:
		data.Verdict = "out"
	default:
		data.Tied = true
		state := odd.Name + " had no opponent in tic tac toe because the number of players was odd. The losers voted on kicking them, and it is a tie."
		v, ok := askNeuro(ctx, g, "wait",
			func(ctx context.Context) (neurohost.Verdict, bool) { return g.neuro.Judge(ctx, state) },
			func() neurohost.Verdict { return neurohost.Verdict{Verdict: []string{"stay", "out"}[rand.N(2)]} })
		data.Verdict, data.ByNeuro = v.Verdict, ok
		g.mu.Lock()
		g.says = v.Comment
		g.mu.Unlock()
	}
	g.show(ctx, "reveal", 6*time.Second, data)
	return data.Verdict == "out"
}

func acceptVote(_ *Player, raw json.RawMessage) (any, error) {
	var s string
	if json.Unmarshal(raw, &s) != nil || s != "stay" && s != "out" {
		return nil, errors.New("Vote stay or out.")
	}
	return s, nil
}
