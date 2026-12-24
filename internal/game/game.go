// Package game runs the show: one room, its players and bots, and the rounds.
package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/shuwudow/NeuroBox/internal/neurohost"
)

const (
	maxNameLength  = 16
	reconnectGrace = 30 * time.Second
)

var botNames = []string{
	"Bolt", "Crumb", "Pixel", "Waffle", "Turbo", "Noodle", "Glitch", "Biscuit", "Sprocket",
	"Gizmo", "Pickle", "Widget", "Muffin", "Static", "Domino", "Radish", "Zippy", "Toaster", "Moss", "Button",
}

// Placeholder avatars, until there is real art.
var emojis = strings.Fields(`🐶 🐱 🐭 🐹 🐰 🦊 🐻 🐼 🐨 🐯 🦁 🐮 🐷 🐸 🐵 🐔 🐧 🐦 🐤 🦆 🦅 🦉 🦇 🐺 🐗 🐴 🦄 🐝 🐛 🦋
	🐌 🐞 🐜 🐢 🐍 🦎 🦖 🐙 🦑 🦐 🦀 🐡 🐠 🐬 🐳 🦈 🐊 🐘 🦒 🦔 🌵 🍄 🌻 🍎 🍋 🍉 🍇 🍓 🍍 🥝 🥑 🌽 🥕 🥐 🧀 🍕 🌮 🍩 🍿 🎃
	👻 👽 🤖 👾 🚀 🎲 🎸 🎩 🧸 🧦`)

type Config struct {
	Bots       int
	MaxPlayers int
	HostKey    string   // empty: everyone may use the host buttons
	Blocked    []string // names containing one of these words are refused
	Games      []string // minigames to start with, in this order; after them they are random
	Pace       float64  // multiplies every timer; tests use a tiny value
}

type Player struct {
	ID    int
	Name  string
	Emoji string
	Bot   bool
	Alive bool // still in the running; people who join mid-game watch until the next one

	token  string
	conns  int
	leftAt time.Time
	turn   bool   // may choose something right now
	choice any    // the answer to the current minigame, nil if none
	tag    string // that answer as shown on the player's tile once it is revealed
}

// invincible players can't be buzzed out.
func (p *Player) invincible() bool { return strings.EqualFold(p.Name, "invincible") }

// acceptFunc checks a player's input and returns it as their final choice, or
// nil if they are not done yet. It is called with mu held.
type acceptFunc func(p *Player, raw json.RawMessage) (any, error)

type Game struct {
	cfg   Config
	neuro *neurohost.Host

	mu       sync.Mutex
	players  []*Player
	kicked   map[string]bool // tokens
	nextID   int
	running  bool
	phase    string
	deadline time.Time
	data     any
	game     string    // current minigame: a key of minigames, "coin" or "vote"
	tiles    []*Player // who is on the grid, in a stable order
	showOut  bool      // buzzed out players stay on the grid until the next minigame
	matches  []*match  // tic tac toe
	drawn    []string  // what Neuro has drawn in this show
	says     string    // Neuro's latest line, shown in her speech bubble
	thinking bool
	accept   acceptFunc

	start chan struct{}
	skip  chan struct{}
	allIn chan struct{}
	dirty chan struct{}
}

func New(cfg Config, host *neurohost.Host) *Game {
	g := &Game{
		cfg: cfg, neuro: host, phase: "lobby", kicked: map[string]bool{},
		start: make(chan struct{}, 1),
		skip:  make(chan struct{}, 1),
		allIn: make(chan struct{}, 1),
		dirty: make(chan struct{}, 1),
	}
	for i := range cfg.Bots {
		name := botNames[i%len(botNames)]
		if i >= len(botNames) {
			name = fmt.Sprintf("%s %d", name, i/len(botNames)+1)
		}
		g.nextID++
		g.players = append(g.players, &Player{ID: g.nextID, Name: name, Emoji: g.freeEmoji(), Bot: true})
	}
	host.OnChange = g.changed
	return g
}

// Run plays games until ctx is cancelled.
func (g *Game) Run(ctx context.Context) {
	for ctx.Err() == nil {
		g.lobby(ctx)
		if ctx.Err() == nil {
			g.play(ctx)
		}
	}
}

func (g *Game) lobby(ctx context.Context) {
	g.mu.Lock()
	g.phase, g.game, g.data, g.deadline, g.accept, g.running = "lobby", "", nil, time.Time{}, nil, false
	g.says, g.thinking, g.showOut, g.matches = "", false, false, nil
	drain(g.start)
	g.mu.Unlock()
	g.changed()

	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			g.dropLeavers()
		case <-g.start:
			g.dropLeavers()
			return
		}
	}
}

func (g *Game) dropLeavers() {
	g.mu.Lock()
	g.players = slices.DeleteFunc(g.players, func(p *Player) bool {
		return !p.Bot && p.conns == 0 && time.Since(p.leftAt) > reconnectGrace
	})
	g.mu.Unlock()
	g.changed()
}

// setPhase starts a phase. The players in who may choose, using accept; nobody
// may if accept is nil.
func (g *Game) setPhase(phase string, d time.Duration, data any, who []*Player, accept acceptFunc) {
	g.mu.Lock()
	g.phase, g.data, g.accept, g.thinking = phase, data, accept, false
	g.deadline = time.Time{}
	if d > 0 {
		g.deadline = time.Now().Add(g.scale(d))
	}
	if accept != nil {
		for _, p := range g.players {
			p.turn = false
		}
		for _, p := range who {
			p.turn, p.choice, p.tag = true, nil, ""
		}
	}
	drain(g.skip)
	drain(g.allIn)
	g.mu.Unlock()
	g.changed()
}

func (g *Game) scale(d time.Duration) time.Duration {
	return time.Duration(float64(d) * g.cfg.Pace)
}

// show displays a result for d, or until the host skips it.
func (g *Game) show(ctx context.Context, phase string, d time.Duration, data any) {
	g.setPhase(phase, d, data, nil, nil)
	select {
	case <-time.After(g.scale(d)):
	case <-g.skip:
	case <-ctx.Done():
	}
}

// collect lets the players in who choose. Bots submit botChoice at a random
// moment, or at once if the host skips. It ends when time is up, everybody has
// answered, or the host skips.
func (g *Game) collect(ctx context.Context, who []*Player, d time.Duration, data any, accept acceptFunc, botChoice func() any) {
	g.setPhase("play", d, data, who, accept)

	ctx, cancel := context.WithTimeout(ctx, g.scale(d))
	defer cancel()
	g.mu.Lock()
	g.checkAllIn() // everybody may have left already
	botMoves := map[*Player]json.RawMessage{}
	for _, p := range who {
		if !p.Bot {
			continue
		}
		delay := g.scale(time.Second + rand.N(d/2))
		raw, _ := json.Marshal(botChoice())
		botMoves[p] = raw
		time.AfterFunc(delay, func() {
			if ctx.Err() == nil {
				_ = g.Submit(p, "play", raw)
			}
		})
	}
	g.mu.Unlock()

	select {
	case <-ctx.Done():
	case <-g.allIn:
	case <-g.skip:
		for p, raw := range botMoves {
			_ = g.Submit(p, "play", raw)
		}
	}
	g.mu.Lock()
	g.accept = nil
	g.mu.Unlock()
}

// askNeuro waits for Neuro after the players have locked in, so nothing she
// says out loud can give her choice away. If she can't answer, the game rolls
// the dice for her and says so.
func askNeuro[T any](ctx context.Context, g *Game, phase string, ask func(context.Context) (T, bool), fallback func() T) (T, bool) {
	g.setPhase(phase, 0, nil, nil, nil)
	g.mu.Lock()
	g.thinking = true
	g.mu.Unlock()
	g.changed()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-g.skip:
			cancel()
		case <-stop:
		}
	}()

	v, ok := ask(ctx)
	if !ok {
		v = fallback()
	}
	g.mu.Lock()
	g.thinking = false
	g.mu.Unlock()
	return v, ok
}

// Submit passes on a player's input for the named phase. A choice is final.
func (g *Game) Submit(p *Player, phase string, raw json.RawMessage) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.accept == nil || g.phase != phase {
		return errors.New("Too late, answers are locked.")
	}
	if !p.turn {
		return errors.New("You are watching this one.")
	}
	if p.choice != nil {
		return errors.New("You already answered.")
	}
	choice, err := g.accept(p, raw)
	if err != nil {
		return err
	}
	p.choice = choice
	g.checkAllIn()
	g.changed()
	return nil
}

// checkAllIn must be called with mu held.
func (g *Game) checkAllIn() {
	if g.accept == nil {
		return
	}
	for _, p := range g.players {
		if p.turn && p.choice == nil && (p.Bot || p.conns > 0) {
			return
		}
	}
	signal(g.allIn)
}

// Join adds a player, or gives a returning one their seat back.
func (g *Game) Join(name, token string) (*Player, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	defer g.changed()

	if len(token) < 16 || len(token) > 64 {
		return nil, errors.New("Bad session token, please refresh the page.")
	}
	if g.kicked[token] {
		return nil, errors.New("The host removed you from this room.")
	}
	for _, p := range g.players {
		if p.token == token {
			p.conns++
			return p, nil
		}
	}
	name, err := g.cleanName(name)
	if err != nil {
		return nil, err
	}
	if len(g.players) >= g.cfg.MaxPlayers {
		return nil, errors.New("The room is full.")
	}
	g.nextID++
	p := &Player{ID: g.nextID, Name: name, Emoji: g.freeEmoji(), token: token, conns: 1}
	g.players = append(g.players, p)
	return p, nil
}

// cleanName keeps names short and plain, because they reach Neuro and the stream.
func (g *Game) cleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" _-", r) {
			return r
		}
		return -1
	}, name)), " ")
	if r := []rune(name); len(r) > maxNameLength {
		name = strings.TrimSpace(string(r[:maxNameLength]))
	}
	if len([]rune(name)) < 2 {
		return "", errors.New("Pick a nickname with at least 2 letters or digits.")
	}
	squashed := strings.ToLower(strings.NewReplacer(" ", "", "_", "", "-", "").Replace(name))
	for _, word := range g.cfg.Blocked {
		if strings.Contains(squashed, word) {
			return "", errors.New("Please pick another nickname.")
		}
	}
	taken := func(n string) bool {
		return slices.ContainsFunc(g.players, func(p *Player) bool { return strings.EqualFold(p.Name, n) })
	}
	unique := name
	for i := 2; taken(unique); i++ {
		unique = fmt.Sprintf("%s %d", name, i)
	}
	return unique, nil
}

func (g *Game) Leave(p *Player) {
	g.mu.Lock()
	p.conns--
	p.leftAt = time.Now()
	g.checkAllIn()
	g.mu.Unlock()
	g.changed()
}

// IsHost reports whether key unlocks the host buttons.
func (g *Game) IsHost(key string) bool {
	return g.cfg.HostKey == "" || key == g.cfg.HostKey
}

func (g *Game) Start() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.running && len(g.players) > 0 {
		signal(g.start)
	}
}

func (g *Game) Skip() { signal(g.skip) }

func (g *Game) Kick(id int) {
	g.mu.Lock()
	g.players = slices.DeleteFunc(g.players, func(p *Player) bool {
		if p.ID == id {
			g.kicked[p.token] = true
			return true
		}
		return false
	})
	g.checkAllIn()
	g.mu.Unlock()
	g.changed()
}

// freeEmoji picks an avatar nobody has, as long as there are any left.
func (g *Game) freeEmoji() string {
	for _, i := range rand.Perm(len(emojis)) {
		if !slices.ContainsFunc(g.players, func(p *Player) bool { return p.Emoji == emojis[i] }) {
			return emojis[i]
		}
	}
	return emojis[rand.N(len(emojis))]
}

func (g *Game) changed() { signal(g.dirty) }

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func drain(ch chan struct{}) {
	select {
	case <-ch:
	default:
	}
}
