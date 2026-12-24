package game

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	updateEvery  = 200 * time.Millisecond
	messageEvery = 50 * time.Millisecond
	writeTimeout = 10 * time.Second
)

// view is what every browser sees. Anything still secret must not be in here.
type view struct {
	Type      string    `json:"type"`
	Phase     string    `json:"phase"`
	Game      string    `json:"game"`
	LeftMS    int64     `json:"leftMs"` // -1: no timer
	Data      any       `json:"data"`
	Neuro     neuroView `json:"neuro"`
	Tiles     []tile    `json:"tiles"`
	Alive     int       `json:"alive"`
	Accepting bool      `json:"accepting"`
	You       *youView  `json:"you"`
	Host      bool      `json:"host"`
}

type neuroView struct {
	Connected bool   `json:"connected"`
	Name      string `json:"name"`
	Thinking  bool   `json:"thinking"`
	Says      string `json:"says"`
}

// tile is one player on the grid. There can be hundreds, so zero values are
// left out.
type tile struct {
	ID     int    `json:"id"`
	Emoji  string `json:"emoji"`
	Name   string `json:"name"`
	Seat   int    `json:"seat,omitempty"` // the number to stand on in the kick game
	Turn   bool   `json:"turn,omitempty"` // has something to choose right now
	Picked bool   `json:"picked,omitempty"`
	Out    bool   `json:"out,omitempty"`
	Away   bool   `json:"away,omitempty"`
	Tag    string `json:"tag,omitempty"`
}

type youView struct {
	ID     int       `json:"id"`
	Name   string    `json:"name"`
	Emoji  string    `json:"emoji"`
	Alive  bool      `json:"alive"`
	Turn   bool      `json:"turn"` // has something to choose right now
	Choice any       `json:"choice"`
	Match  *ownMatch `json:"match,omitempty"`
}

// snapshot returns the shared view and each player's private part.
func (g *Game) snapshot() (view, map[*Player]*youView) {
	connected, name := g.neuro.Status()
	g.mu.Lock()
	defer g.mu.Unlock()

	v := view{
		Type: "state", Phase: g.phase, Game: g.game, LeftMS: -1, Data: g.data,
		Neuro: neuroView{connected, name, g.thinking, g.says},
		Tiles: []tile{}, Alive: len(g.alive()), Accepting: g.accept != nil,
	}
	if !g.deadline.IsZero() {
		v.LeftMS = max(0, time.Until(g.deadline).Milliseconds())
	}
	// Answers and results stay off the grid until the buzzers go.
	settled := g.phase == "buzz" || g.phase == "back"
	onGrid := g.tiles
	if !g.running {
		onGrid = g.players
	}
	yous := make(map[*Player]*youView)
	for _, p := range g.players {
		if !p.Bot {
			you := &youView{ID: p.ID, Name: p.Name, Emoji: p.Emoji, Alive: p.Alive, Turn: p.turn && g.accept != nil, Choice: p.choice}
			if m, seat := g.matchOf(p); m != nil {
				you.Match = &ownMatch{m.view(), seat, !m.over && m.next == seat, max(0, time.Until(m.moveBy).Milliseconds())}
			}
			yous[p] = you
		}
	}
	for i, p := range onGrid {
		if !slices.Contains(g.players, p) {
			continue // kicked
		}
		t := tile{ID: p.ID, Emoji: p.Emoji, Name: p.Name, Turn: p.turn, Picked: p.turn && p.choice != nil, Away: !p.Bot && p.conns == 0}
		if g.game == "kick" {
			t.Seat = i + 1
		}
		if g.showOut {
			t.Out = !p.Alive
			if settled {
				t.Tag = p.tag
			}
		} else if !p.Alive && g.running {
			continue // buzzed out earlier, the grid closes the gap
		}
		v.Tiles = append(v.Tiles, t)
	}
	return v, yous
}

// Server connects browsers to the game.
type Server struct {
	game *Game
	mu   sync.Mutex
	subs map[*client]struct{}
}

type client struct {
	out    chan any // latest state wins; a slow phone never blocks the room
	errs   chan string
	player *Player
	host   bool
}

func NewServer(g *Game) *Server {
	return &Server{game: g, subs: map[*client]struct{}{}}
}

// Run pushes state changes to all browsers, a few times per second at most.
func (s *Server) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.game.dirty:
		}
		v, yous := s.game.snapshot()
		s.mu.Lock()
		for c := range s.subs {
			mine := v
			mine.Host = c.host
			if c.player != nil {
				mine.You = yous[c.player] // nil once kicked
			}
			select {
			case <-c.out:
			default:
			}
			c.out <- mine
		}
		s.mu.Unlock()

		select {
		case <-ctx.Done():
			return
		case <-time.After(min(updateEvery, s.game.scale(updateEvery))):
		}
	}
}

type request struct {
	Type  string          `json:"type"`
	Name  string          `json:"name"`
	Token string          `json:"token"`
	Key   string          `json:"key"`
	Phase string          `json:"phase"`
	Value json.RawMessage `json:"value"`
	ID    int             `json:"id"`
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{ // also rejects other origins
		CompressionMode: websocket.CompressionNoContextTakeover, // the grid is repetitive
	})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4 << 10)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	c := &client{out: make(chan any, 1), errs: make(chan string, 4), host: s.game.IsHost("")}
	s.mu.Lock()
	s.subs[c] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, c)
		s.mu.Unlock()
		if c.player != nil {
			s.game.Leave(c.player)
		}
	}()
	s.game.changed()

	go func() {
		defer cancel()
		ping := time.NewTicker(20 * time.Second)
		defer ping.Stop()
		for {
			// The write timeout must not start before there is something to write.
			var write func(context.Context) error
			select {
			case v := <-c.out:
				write = func(ctx context.Context) error { return wsjson.Write(ctx, conn, v) }
			case msg := <-c.errs:
				write = func(ctx context.Context) error {
					return wsjson.Write(ctx, conn, map[string]string{"type": "error", "message": msg})
				}
			case <-ping.C:
				write = conn.Ping
			case <-ctx.Done():
				return
			}
			wctx, done := context.WithTimeout(ctx, writeTimeout)
			err := write(wctx)
			done()
			if err != nil {
				return
			}
		}
	}()

	for {
		var req request
		if wsjson.Read(ctx, conn, &req) != nil {
			return
		}
		if err := s.handle(c, req); err != nil {
			select {
			case c.errs <- err.Error():
			default:
			}
		}
		time.Sleep(messageEvery) // plenty for a person, dull for a spammer
	}
}

func (s *Server) handle(c *client, req request) error {
	g := s.game
	switch req.Type {
	case "join":
		if c.player != nil {
			return nil
		}
		p, err := g.Join(req.Name, req.Token)
		if err != nil {
			return err
		}
		s.mu.Lock()
		c.player = p
		s.mu.Unlock()
	case "host":
		s.mu.Lock()
		c.host = g.IsHost(req.Key)
		s.mu.Unlock()
	case "choose":
		if c.player != nil {
			return g.Submit(c.player, req.Phase, req.Value)
		}
	case "start", "skip", "kick":
		if !c.host {
			return nil
		}
		switch req.Type {
		case "start":
			g.Start()
		case "skip":
			g.Skip()
		case "kick":
			g.Kick(req.ID)
		}
	}
	g.changed()
	return nil
}
