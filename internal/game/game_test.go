package game

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/shuwudow/NeuroBox/internal/mockneuro"
	"github.com/shuwudow/NeuroBox/internal/neurohost"
)

const testToken = "0123456789abcdef"

// playThrough runs one full game over real websockets, with bots and one human,
// and returns every state the human saw.
func playThrough(t *testing.T, mock *mockneuro.Server, bots int, games ...string) []map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	host := &neurohost.Host{Timeout: 5 * time.Second}
	if mock != nil {
		srv := httptest.NewServer(mock)
		defer srv.Close()
		t.Setenv("NEURO_SDK_WS_URL", "ws"+strings.TrimPrefix(srv.URL, "http"))
	}
	g := New(Config{Bots: bots, MaxPlayers: 100, Pace: 0.02, Games: games}, host)
	if mock != nil {
		hostCtx, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { host.Run(hostCtx); close(done) }()
		defer func() { stop(); <-done }()
	}
	sockets := NewServer(g)
	go sockets.Run(ctx)
	go g.Run(ctx)
	web := httptest.NewServer(sockets)
	defer web.Close()

	conn, _, err := websocket.Dial(ctx, web.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)
	say := func(v any) {
		if err := wsjson.Write(ctx, conn, v); err != nil {
			t.Fatal(err)
		}
	}
	say(map[string]any{"type": "join", "name": "Ignas <b>", "token": testToken})

	answers := map[string]any{
		"number": 50, "mind": "B", "coin": "heads", "vote": "out", "draw": "a turtel",
		"cookie": map[string]string{"dough": "vanilla", "icing": "glaze", "coloring": "pink", "decorations": "stars"},
	}
	var seen []map[string]any
	started, answeredKey := false, ""
	for {
		var s map[string]any
		if err := wsjson.Read(ctx, conn, &s); err != nil {
			t.Fatalf("after %d states: %v", len(seen), err)
		}
		if s["type"] == "error" {
			t.Logf("server said: %v", s["message"])
			continue
		}
		seen = append(seen, s)
		phase, name := s["phase"].(string), s["game"].(string)
		connected := s["neuro"].(map[string]any)["connected"].(bool)
		if !started && s["you"] != nil && (mock == nil || connected) {
			started = true
			say(map[string]any{"type": "start"})
		}
		if you, _ := s["you"].(map[string]any); s["accepting"] == true && you["turn"] == true {
			data, _ := json.Marshal(s["data"])
			value := answers[name]
			if name == "tictactoe" {
				m := you["match"].(map[string]any)
				if m["yours"] != true {
					continue
				}
				board := m["board"].(string)
				value, data = strings.Index(board, "."), []byte(board)
			}
			if key := name + string(data); key != answeredKey {
				answeredKey = key
				say(map[string]any{"type": "choose", "phase": phase, "value": value})
			}
		}
		if phase == "winner" {
			return seen
		}
	}
}

func reveal(states []map[string]any, game string) map[string]any {
	for _, s := range states {
		if s["phase"] == "reveal" && s["game"] == game {
			return s["data"].(map[string]any)
		}
	}
	return nil
}

func TestFullGame(t *testing.T) {
	var mu sync.Mutex
	open, failures := 0, 0
	mock := &mockneuro.Server{MinDelay: 5 * time.Millisecond, MaxDelay: 30 * time.Millisecond, BadData: 0.4}
	mock.OnMessage = func(command string, data json.RawMessage) {
		mu.Lock()
		defer mu.Unlock()
		switch command {
		case "actions/force":
			if open++; open > 1 {
				t.Error("two forces in flight")
			}
		case "action/result":
			if strings.Contains(string(data), `"success":true`) {
				open--
			} else {
				failures++
			}
		}
	}
	states := playThrough(t, mock, 40, "kick", "tictactoe", "cookie", "draw", "number", "mind")

	for _, game := range []string{"kick", "cookie", "draw"} {
		if d := reveal(states, game); d == nil || d["byNeuro"] != true {
			t.Errorf("%s was not decided by Neuro: %v", game, d)
		}
	}
	roasted, starters := false, 41.0
	alive := 41.0
	for _, s := range states {
		roasted = roasted || s["phase"] == "roast"
		if d, ok := s["data"].(map[string]any); ok && s["accepting"] == true {
			for _, secret := range []string{"answer", "cookie", "number", "side", "verdict"} {
				if d[secret] != nil {
					t.Errorf("%s leaked %q while players were choosing", s["game"], secret)
				}
			}
			for _, x := range s["tiles"].([]any) {
				if x.(map[string]any)["tag"] != nil {
					t.Errorf("%s showed somebody's answer early", s["game"])
				}
			}
		}
		if s["phase"] == "intro" {
			if n := s["alive"].(float64); starters > safeCrowd && n*3 <= starters {
				t.Errorf("only %v of %v left before %s", n, starters, s["game"])
			}
			starters = s["alive"].(float64)
			if n := s["alive"].(float64); n > alive {
				t.Errorf("%v players at the start of %s, had %v", n, s["game"], alive)
			} else {
				alive = n
			}
			if n := len(s["tiles"].([]any)); float64(n) != s["alive"] {
				t.Errorf("%d tiles for %v players", n, s["alive"])
			}
		}
	}
	if !roasted {
		t.Error("nobody got roasted")
	}
	if n := states[len(states)-1]["alive"].(float64); n != 1 {
		t.Errorf("%v winners", n)
	}
	t.Logf("%d invalid answers were rejected and retried", failures)
}

// Neuro may act before the force arrives. That must still count.
func TestEagerNeuro(t *testing.T) {
	states := playThrough(t, &mockneuro.Server{Eager: true}, 9, "kick", "cookie")
	for _, game := range []string{"kick", "cookie"} {
		if d := reveal(states, game); d == nil || d["byNeuro"] != true {
			t.Errorf("%s: early answer was lost: %v", game, d)
		}
	}
}

func TestGameWithoutNeuro(t *testing.T) {
	states := playThrough(t, nil, 9, "cookie", "draw", "tictactoe")
	if d := reveal(states, "cookie"); d["byNeuro"] != false {
		t.Errorf("claimed Neuro answered: %v", d)
	}
	for _, s := range states {
		if s["phase"] == "roast" {
			t.Fatal("showed a roast Neuro never wrote")
		}
	}
}

func contestants(choices ...any) *Game {
	g := New(Config{Bots: len(choices), Pace: 1}, &neurohost.Host{})
	for i, p := range g.players {
		p.Alive, p.choice = true, choices[i]
	}
	return g
}

func TestScoreNumbers(t *testing.T) {
	for _, tc := range []struct {
		name    string
		choices []any
		out     int
	}{
		{"a fifth of ten", []any{50, 51, 52, 53, 54, 55, 56, 57, 90, 91}, 2},
		{"a fifth is rounded down", []any{50, 51, 52, 53, 54, 55, 56, 57, 91}, 1},
		{"the same number at the limit", []any{50, 51, 52, 53, 54, 55, 56, 90, 90, 91}, 3},
		{"the same distance at the limit", []any{50, 51, 52, 53, 54, 55, 56, 10, 90, 91}, 3},
		{"a tie above the limit", []any{50, 51, 52, 53, 54, 55, 56, 57, 90, 90}, 2},
		{"small groups lose one", []any{50, 60, 70}, 1},
		{"no answer is furthest", []any{1, nil}, 1},
		{"all tied, so settle keeps them", []any{60, 40}, 2},
	} {
		if out := contestants(tc.choices...).scoreNumbers(50); len(out) != tc.out {
			t.Errorf("%s: %d out, want %d", tc.name, len(out), tc.out)
		}
	}
}

// Shows without Neuro and with people who never answer still end with one
// winner, and the number game comes up at most once.
func TestShowsEnd(t *testing.T) {
	for i := range 60 {
		g := New(Config{Bots: i % 13, MaxPlayers: 99, Pace: 0.00005}, &neurohost.Host{})
		for _, token := range []string{"a", "b"} {
			if _, err := g.Join("Sleepy", testToken+token); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		numbers, stop, done := 0, make(chan struct{}), make(chan struct{})
		go func() {
			defer close(done)
			last := ""
			for {
				select {
				case <-stop:
					return
				default:
				}
				g.mu.Lock()
				if g.game != last {
					if last = g.game; last == "number" {
						numbers++
					}
				}
				g.mu.Unlock()
				time.Sleep(20 * time.Microsecond)
			}
		}()
		g.play(ctx)
		close(stop)
		<-done
		if ctx.Err() != nil || g.countAlive() != 1 || numbers > 1 {
			t.Fatalf("show %d: %d players left, %d number games, %v", i, g.countAlive(), numbers, ctx.Err())
		}
		cancel()
	}
}

func TestScoreCookies(t *testing.T) {
	order := neurohost.Cookie{Dough: "vanilla", Icing: "glaze", Coloring: "pink", Decorations: "stars"}
	half := neurohost.Cookie{Dough: "vanilla", Icing: "glaze", Coloring: "teal", Decorations: "hearts"}
	none := neurohost.Cookie{Dough: "chocolate", Icing: "drizzle", Coloring: "teal", Decorations: "hearts"}
	one := neurohost.Cookie{Dough: "vanilla", Icing: "drizzle", Coloring: "teal", Decorations: "hearts"}
	if out := contestants(order, half, half, one, one, none, nil).scoreCookies(order); len(out) != 4 {
		t.Errorf("%d out, want the four with fewer than two right", len(out))
	}
}

func TestTooMany(t *testing.T) {
	for _, tc := range []struct {
		starters, out, flips int
		want                 bool
	}{
		{10, 5, 0, false}, {10, 6, 0, true}, {10, 7, 1, true}, {10, 6, 1, false},
		{12, 8, 1, true}, {12, 7, 1, false}, {9, 5, 0, true}, {8, 7, 0, false},
	} {
		if got := tooMany(tc.starters, tc.out, tc.flips); got != tc.want {
			t.Errorf("%d of %d out after %d flips: %v", tc.out, tc.starters, tc.flips, got)
		}
	}
}

// If everybody fails, everybody stays. Otherwise coins fly until less than two
// thirds are out.
func TestSettle(t *testing.T) {
	for range 50 {
		g := New(Config{Bots: 12, Pace: 0.0001}, &neurohost.Host{})
		for _, p := range g.players {
			p.Alive = true
		}
		g.settle(t.Context(), g.contestants())
		if n := g.countAlive(); n != 12 {
			t.Fatalf("everybody failed, %d of 12 stayed", n)
		}
		g.settle(t.Context(), g.contestants()[1:])
		if n := g.countAlive(); n <= 4 {
			t.Fatalf("%d of 12 left after the coinflips", n)
		}
	}
}

func TestDrawings(t *testing.T) {
	field, _ := reflect.TypeFor[neurohost.Drawing]().FieldByName("Picture")
	var names []string
	for _, d := range drawings {
		names = append(names, d.name)
	}
	if want := "enum=" + strings.Join(names, "|"); field.Tag.Get("neuro") != want {
		t.Errorf("Neuro can choose %q, the drawings are %q", field.Tag.Get("neuro"), want)
	}
	for guess, want := range map[string]bool{
		"turtle": true, " A Turtle! ": true, "turtels": false, "turtel": true, "trutle": true, "turtles": true,
		"tortoise": true, "table": false, "t": false, "": false, "turtle cat rocket": false,
	} {
		if got := findDrawing("turtle").matches(guess); got != want {
			t.Errorf("guess %q for a turtle: %v", guess, got)
		}
	}
	if findDrawing("cat").matches("car") {
		t.Error("a car is not a cat")
	}
}

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		cells  []int
		winner int
	}{
		{[]int{0, 3, 1, 4, 2}, 0},
		{[]int{0, 2, 1, 4, 8, 6}, 1},
		{[]int{0, 1, 2, 4, 3, 5, 7, 6, 8}, -1},
	} {
		m := newMatch(&Player{}, &Player{})
		for i, c := range tc.cells {
			if m.over {
				t.Errorf("%v ended after %d moves", tc.cells, i)
			}
			m.place(c)
		}
		if !m.over || m.winner != tc.winner {
			t.Errorf("%v: over %v, winner %d", tc.cells, m.over, m.winner)
		}
	}
}

func TestAddress(t *testing.T) {
	p := &Player{Name: "Bolt", Emoji: "🐶"}
	for text, want := range map[string]string{
		"Bold of you.":       "🐶 Bolt! Bold of you.",
		"Oh Bolt, why?":      "Oh 🐶 Bolt, why?",
		"🐶 Bolt, impressive": "🐶 Bolt, impressive",
	} {
		if got := address(p, text); got != want {
			t.Errorf("%q became %q", text, got)
		}
	}
}

func TestJoin(t *testing.T) {
	g := New(Config{MaxPlayers: 3, Blocked: []string{"badword"}}, &neurohost.Host{})
	a, err := g.Join("Vedal", testToken)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := g.Join("other", testToken); again != a {
		t.Error("a refresh lost the seat")
	}
	if b, err := g.Join("vedal", testToken+"b"); err != nil || b.Name != "vedal 2" {
		t.Errorf("duplicate name: %v %v", b, err)
	}
	for _, name := range []string{"", "!", "bad_Word", "b a d w o r d"} {
		if _, err := g.Join(name, testToken+"c"); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	g.Kick(a.ID)
	if _, err := g.Join("Vedal", testToken); err == nil {
		t.Error("a kicked player got back in")
	}
}

func TestInvincibleAlwaysWins(t *testing.T) {
	for _, name := range Minigames() {
		for i := range 20 {
			g := New(Config{Bots: 1 + i, MaxPlayers: 99, Pace: 0.00005, Games: []string{name, name, name}}, &neurohost.Host{})
			hero, err := g.Join("InVincible", testToken)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			g.play(ctx)
			if ctx.Err() != nil || !hero.Alive || g.countAlive() != 1 {
				t.Fatalf("%s with %d bots: %d players left, invincible in: %v, %v", name, 1+i, g.countAlive(), hero.Alive, ctx.Err())
			}
			cancel()
		}
	}
}

func TestSkipRushesBots(t *testing.T) {
	g := New(Config{Bots: 9, Pace: 1}, &neurohost.Host{})
	for _, p := range g.players {
		p.Alive = true
	}
	time.AfterFunc(50*time.Millisecond, g.Skip)
	start := time.Now()
	g.collect(t.Context(), g.contestants(), time.Minute, nil, acceptNumber, func() any { return 7 })
	for _, p := range g.players {
		if p.choice != 7 {
			t.Errorf("%s chose %v", p.Name, p.choice)
		}
	}

	g.matches = nil
	for i := 0; i < 8; i += 2 {
		m := newMatch(g.players[i], g.players[i+1])
		g.startMove(m)
		g.matches = append(g.matches, m)
	}
	time.AfterFunc(50*time.Millisecond, g.Skip)
	g.runMatches(t.Context(), nil)
	for i, m := range g.matches {
		if !m.over {
			t.Errorf("match %d is not over", i)
		}
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("the bots took %s", d)
	}
}
