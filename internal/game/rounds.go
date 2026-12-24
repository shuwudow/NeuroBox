package game

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/shuwudow/NeuroBox/internal/neurohost"
)

const (
	lastFew      = 3 // from here on Neuro gets to know the players by name
	maxStuck     = 2 // after this many minigames without a loser, she kicks somebody
	cookieNeeded = 2 // matching ingredients to stay in
	safeCrowd    = 8 // up to this many players, a minigame may buzz out any number

	noAnswer = 1000 // distance of someone who didn't pick a number
)

var letters = []string{"A", "B", "C", "D"}

var minigames = map[string]func(*Game, context.Context){
	"cookie":    (*Game).cookieGame,
	"mind":      (*Game).mindGame,
	"number":    (*Game).numberGame,
	"draw":      (*Game).drawGame,
	"kick":      (*Game).kickGame,
	"tictactoe": (*Game).duelGame,
}

// Minigames lists the names Config.Games accepts.
func Minigames() []string { return slices.Sorted(maps.Keys(minigames)) }

// play runs one show: random minigames until one player is left.
func (g *Game) play(ctx context.Context) {
	g.mu.Lock()
	g.running, g.says, g.drawn = true, "", nil
	for _, p := range g.players {
		p.choice, p.tag, p.turn, p.Alive = nil, "", false, true
	}
	g.mu.Unlock()

	g.neuro.Tell(ctx, fmt.Sprintf("A new NeuroBox show starts with %d players and you are the star. "+
		"Every minigame buzzes players out until one is left, and your choices decide who. The game asks you whenever it needs a decision.", g.countAlive()), true)

	queue := slices.Clone(g.cfg.Games)
	last, stuck, numberPlayed := "", 0, false
	for ctx.Err() == nil {
		before := g.countAlive()
		if before < 2 {
			break
		}
		for len(queue) == 0 || stuck < maxStuck && queue[0] == "number" && numberPlayed {
			if len(queue) > 0 {
				queue = queue[1:]
			} else {
				queue = shuffledGames(last)
			}
		}
		// Rounds where everybody fails or draws would otherwise drag on.
		name := "kick"
		if stuck < maxStuck {
			name, queue = queue[0], queue[1:]
		}
		numberPlayed = numberPlayed || name == "number"
		minigames[name](g, ctx)
		last = name
		if stuck++; g.countAlive() < before || name == "kick" {
			stuck = 0
		}
	}
	g.winner(ctx)
}

// shuffledGames returns every minigame once, not starting with the last one.
func shuffledGames(last string) []string {
	names := Minigames()
	for {
		rand.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
		if names[0] != last {
			return names
		}
	}
}

// intro shows the title card and puts the remaining players on the grid.
func (g *Game) intro(ctx context.Context, game string) {
	g.mu.Lock()
	g.game, g.says, g.showOut = game, "", false
	g.tiles = g.alive()
	for _, p := range g.players {
		p.choice, p.tag, p.turn = nil, "", false
	}
	g.mu.Unlock()
	g.show(ctx, "intro", 5*time.Second, nil)
}

// buzzData lists what just happened on the grid.
type buzzData struct {
	Out   []int `json:"out,omitempty"`
	Saved []int `json:"saved,omitempty"`
	// AllFailed: everybody would have been out, so everybody stays.
	AllFailed bool `json:"allFailed"`
}

// settle ends a minigame: it buzzes out everyone in out, and flips coins if
// those are too many. If nobody would be left, everybody stays.
func (g *Game) settle(ctx context.Context, out []*Player) {
	starters := g.countAlive()
	out = slices.DeleteFunc(out, (*Player).invincible)
	if len(out) > 0 && len(out) >= starters {
		g.setTableau()
		g.show(ctx, "buzz", 5*time.Second, buzzData{AllFailed: true})
		return
	}
	g.buzz(ctx, out)
	g.coinflips(ctx, starters, out)
}

// setTableau keeps everyone on the grid with their answers until the next intro.
func (g *Game) setTableau() {
	g.mu.Lock()
	g.showOut = true
	g.mu.Unlock()
}

func (g *Game) buzz(ctx context.Context, out []*Player) {
	g.setTableau()
	var data buzzData
	g.mu.Lock()
	for _, p := range out {
		p.Alive = false
		data.Out = append(data.Out, p.ID)
	}
	g.mu.Unlock()
	g.show(ctx, "buzz", 7*time.Second, data)
}

// tooMany is the rule for coinflips. Once more than half of the starters are
// out there is a flip, and it repeats until less than two thirds are out.
func tooMany(starters, out, flips int) bool {
	if starters <= safeCrowd {
		return false
	}
	if flips == 0 {
		return out*2 > starters
	}
	return out*3 >= starters*2
}

type coinData struct {
	Players int    `json:"players"` // how many are flipping
	Side    string `json:"side,omitempty"`
	ByNeuro bool   `json:"byNeuro"`
}

// coinflips gives the buzzed out players a way back when too many are out.
func (g *Game) coinflips(ctx context.Context, starters int, out []*Player) {
	sides := []string{"heads", "tails"}
	for flips := 0; tooMany(starters, len(out), flips) && ctx.Err() == nil; flips++ {
		g.mu.Lock()
		g.game, g.says = "coin", ""
		out = slices.DeleteFunc(slices.Clone(out), func(p *Player) bool { return !slices.Contains(g.players, p) })
		g.mu.Unlock()
		if len(out) == 0 {
			return
		}
		data := coinData{Players: len(out)}
		g.collect(ctx, out, 12*time.Second, data, func(_ *Player, raw json.RawMessage) (any, error) {
			var s string
			if json.Unmarshal(raw, &s) != nil || !slices.Contains(sides, s) {
				return nil, errors.New("Call heads or tails.")
			}
			return s, nil
		}, func() any { return sides[rand.N(2)] })

		state := fmt.Sprintf("%d of %d players were buzzed out.", len(out), starters)
		coin, byNeuro := askNeuro(ctx, g, "wait",
			func(ctx context.Context) (neurohost.CoinFlip, bool) { return g.neuro.FlipCoin(ctx, state) },
			func() neurohost.CoinFlip { return neurohost.CoinFlip{Side: sides[rand.N(2)]} })
		data.Side, data.ByNeuro = coin.Side, byNeuro
		g.mu.Lock()
		g.says = coin.Comment
		g.mu.Unlock()
		g.show(ctx, "reveal", 6*time.Second, data)

		var back buzzData
		var still []*Player
		g.mu.Lock()
		for _, p := range out {
			if p.choice == nil { // didn't call it, so the side is random
				p.choice = sides[rand.N(2)]
			}
			p.tag = strings.ToUpper(p.choice.(string))
			if p.choice == coin.Side {
				p.Alive = true
				back.Saved = append(back.Saved, p.ID)
			} else {
				still = append(still, p)
			}
		}
		out = still
		g.mu.Unlock()
		g.show(ctx, "back", 6*time.Second, back)
	}
}

type cookieData struct {
	Parts   []neurohost.CookiePart `json:"parts"`
	Cookie  *neurohost.Cookie      `json:"cookie,omitempty"`
	ByNeuro bool                   `json:"byNeuro"`
}

func (g *Game) cookieGame(ctx context.Context) {
	g.intro(ctx, "cookie")
	data := cookieData{Parts: neurohost.CookieParts()}
	g.collect(ctx, g.contestants(), 45*time.Second, data, acceptCookie, func() any { return randomCookie() })

	var comment string
	cookie, byNeuro := askNeuro(ctx, g, "wait", func(ctx context.Context) (neurohost.Cookie, bool) {
		c, text, ok := g.neuro.BakeCookie(ctx, g.headcount())
		comment = text
		return c, ok
	}, randomCookie)

	data.Cookie, data.ByNeuro = &cookie, byNeuro
	g.mu.Lock()
	g.says = comment
	out := g.scoreCookies(cookie)
	star := g.randomBaker()
	var baked neurohost.Cookie
	if star != nil {
		baked = star.choice.(neurohost.Cookie) // a coinflip may replace it
	}
	g.mu.Unlock()

	g.show(ctx, "reveal", 9*time.Second, data)
	g.settle(ctx, out)
	g.roast(ctx, cookie, baked, star)
}

// scoreCookies returns who got fewer than cookieNeeded parts right. It must be
// called with mu held.
func (g *Game) scoreCookies(order neurohost.Cookie) (out []*Player) {
	for _, p := range g.alive() {
		n := 0
		p.tag = "-"
		if c, ok := p.choice.(neurohost.Cookie); ok {
			n = matching(c, order)
			p.tag = fmt.Sprintf("%d/4", n)
		}
		if n < cookieNeeded {
			out = append(out, p)
		}
	}
	return out
}

// randomBaker returns someone who served a cookie, or nil. mu must be held.
func (g *Game) randomBaker() *Player {
	bakers := slices.DeleteFunc(g.alive(), func(p *Player) bool { return p.choice == nil })
	if len(bakers) == 0 {
		return nil
	}
	return bakers[rand.N(len(bakers))]
}

type roastData struct {
	Name   string           `json:"name"`
	Emoji  string           `json:"emoji"`
	Text   string           `json:"text"`
	Cookie neurohost.Cookie `json:"cookie"`
}

func (g *Game) roast(ctx context.Context, order, baked neurohost.Cookie, p *Player) {
	if p == nil || ctx.Err() != nil {
		return
	}
	g.mu.Lock()
	fate := "got buzzed out"
	if p.Alive {
		fate = "survived"
	}
	g.says = "" // the roast gets the whole stage
	g.mu.Unlock()
	who := p.Emoji + " " + p.Name
	state := fmt.Sprintf("You ordered: %s.\n%s baked: %s. That is %d of 4 right, and %s %s.",
		describe(order), who, describe(baked), matching(baked, order), p.Name, fate)
	text, ok := askNeuro(ctx, g, "roast_wait",
		func(ctx context.Context) (string, bool) { return g.neuro.React(ctx, state) },
		func() string { return "" })
	if ok { // a made-up roast would put words in her mouth
		g.show(ctx, "roast", 10*time.Second, roastData{p.Name, p.Emoji, address(p, text), baked})
	}
}

// address makes sure a line speaks to p by emoji and name.
func address(p *Player, text string) string {
	who := p.Emoji + " " + p.Name
	switch {
	case strings.Contains(text, who):
		return text
	case strings.Contains(text, p.Name):
		return strings.Replace(text, p.Name, who, 1)
	}
	return who + "! " + text
}

func acceptCookie(_ *Player, raw json.RawMessage) (any, error) {
	var c neurohost.Cookie
	if json.Unmarshal(raw, &c) != nil || !c.Valid() {
		return nil, errors.New("Pick one option for each part of the cookie.")
	}
	return c, nil
}

func randomCookie() neurohost.Cookie {
	pick := map[string]string{}
	for _, part := range neurohost.CookieParts() {
		pick[part.Name] = part.Options[rand.N(len(part.Options))]
	}
	return neurohost.Cookie{Dough: pick["dough"], Icing: pick["icing"], Coloring: pick["coloring"], Decorations: pick["decorations"]}
}

func matching(a, b neurohost.Cookie) int {
	n := 0
	for i, v := range a.Values() {
		if v == b.Values()[i] {
			n++
		}
	}
	return n
}

func describe(c neurohost.Cookie) string {
	return fmt.Sprintf("%s dough, %s %s, %s on top", c.Dough, c.Coloring, c.Icing, c.Decorations)
}

type mindData struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Answer   string   `json:"answer,omitempty"`
	ByNeuro  bool     `json:"byNeuro"`
}

func (g *Game) mindGame(ctx context.Context) {
	g.intro(ctx, "mind")
	q, byNeuro := askNeuro(ctx, g, "writing",
		func(ctx context.Context) (neurohost.Question, bool) { return g.neuro.AskQuestion(ctx, g.headcount()) },
		func() neurohost.Question {
			return neurohost.Question{
				Question: "Neuro is not answering. What is she doing?",
				A:        "Napping", B: "Plotting", C: "Singing", D: "Ignoring us on purpose",
				Answer: letters[rand.N(4)],
			}
		})
	data := mindData{Question: q.Question, Options: q.Options(), ByNeuro: byNeuro}
	g.collect(ctx, g.contestants(), 30*time.Second, data, acceptLetter, func() any { return letters[rand.N(4)] })

	data.Answer = q.Answer
	var out []*Player
	g.mu.Lock()
	for _, p := range g.alive() {
		choice, _ := p.choice.(string)
		p.tag = cmp.Or(choice, "-")
		if choice != q.Answer {
			out = append(out, p)
		}
	}
	g.mu.Unlock()

	g.show(ctx, "reveal", 7*time.Second, data)
	g.settle(ctx, out)
}

func acceptLetter(_ *Player, raw json.RawMessage) (any, error) {
	var s string
	if json.Unmarshal(raw, &s) != nil || !slices.Contains(letters, s) {
		return nil, errors.New("Pick A, B, C or D.")
	}
	return s, nil
}

type numberData struct {
	Number  int  `json:"number,omitempty"`
	ByNeuro bool `json:"byNeuro"`
}

// numberGame buzzes out the furthest fifth. It comes up once per show.
func (g *Game) numberGame(ctx context.Context) {
	g.intro(ctx, "number")
	var data numberData
	g.collect(ctx, g.contestants(), 25*time.Second, data, acceptNumber, func() any { return 1 + rand.N(100) })
	state := g.headcount()
	pick, byNeuro := askNeuro(ctx, g, "wait",
		func(ctx context.Context) (neurohost.NumberPick, bool) { return g.neuro.PickNumber(ctx, state) },
		func() neurohost.NumberPick { return neurohost.NumberPick{Number: 1 + rand.N(100)} })

	data.Number, data.ByNeuro = pick.Number, byNeuro
	g.mu.Lock()
	g.says = pick.Comment
	out := g.scoreNumbers(pick.Number)
	g.mu.Unlock()
	g.show(ctx, "reveal", 6*time.Second, data)
	g.settle(ctx, out)
}

func acceptNumber(_ *Player, raw json.RawMessage) (any, error) {
	var n int
	if json.Unmarshal(raw, &n) != nil || n < 1 || n > 100 {
		return nil, errors.New("Pick a whole number from 1 to 100.")
	}
	return n, nil
}

// scoreNumbers returns the furthest fifth of the players, but at least one.
// Everyone tied with the last of them is out too. An invincible player leaves
// their place to the next one. mu must be held.
func (g *Game) scoreNumbers(number int) []*Player {
	alive := g.alive()
	fifth := max(1, len(alive)/5)
	distance := map[*Player]int{}
	for _, p := range alive {
		distance[p], p.tag = noAnswer, "-"
		if n, ok := p.choice.(int); ok {
			distance[p], p.tag = max(n-number, number-n), fmt.Sprint(n)
		}
	}
	alive = slices.DeleteFunc(alive, (*Player).invincible)
	if len(alive) == 0 {
		return nil
	}
	slices.SortStableFunc(alive, func(a, b *Player) int { return cmp.Compare(distance[b], distance[a]) })
	limit := distance[alive[fifth-1]]
	return slices.DeleteFunc(alive, func(p *Player) bool { return distance[p] < limit })
}

type drawData struct {
	Strokes []stroke `json:"strokes"`
	Answer  string   `json:"answer,omitempty"`
	Solved  int      `json:"solved"`
	ByNeuro bool     `json:"byNeuro"`
}

// drawGame shows one of the hardcoded drawings. Players may guess as often as
// they like until time is up.
func (g *Game) drawGame(ctx context.Context) {
	g.intro(ctx, "draw")
	if len(g.drawn) == len(drawings) {
		g.drawn = nil
	}
	name, byNeuro := askNeuro(ctx, g, "writing",
		func(ctx context.Context) (string, bool) { return g.neuro.ChooseDrawing(ctx, g.headcount(), g.drawn) },
		func() string {
			for _, i := range rand.Perm(len(drawings)) {
				if !slices.Contains(g.drawn, drawings[i].name) {
					return drawings[i].name
				}
			}
			return drawings[0].name
		})
	g.drawn = append(g.drawn, name)
	picture := findDrawing(name)

	data := drawData{Strokes: picture.strokes, ByNeuro: byNeuro}
	words := []string{"potato"} // bots know what can come up, plus one bad idea
	for _, d := range drawings {
		words = append(words, d.name)
	}
	g.collect(ctx, g.contestants(), 30*time.Second, data, func(_ *Player, raw json.RawMessage) (any, error) {
		var guess string
		if json.Unmarshal(raw, &guess) != nil || plain(guess) == "" {
			return nil, errors.New("Type what you think it is.")
		}
		if !picture.matches(guess) {
			return nil, errors.New("Nope, that's not it. Keep guessing!")
		}
		return "solved", nil
	}, func() any { return words[rand.N(len(words))] })

	var out []*Player
	g.mu.Lock()
	for _, p := range g.alive() {
		if p.choice == nil {
			p.tag = "✗"
			out = append(out, p)
		} else {
			p.tag = "✓"
			data.Solved++
		}
	}
	g.mu.Unlock()
	data.Answer = name
	g.show(ctx, "reveal", 6*time.Second, data)
	g.settle(ctx, out)
}

type kickData struct {
	Number  int    `json:"number"`
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Emoji   string `json:"emoji"`
	ByNeuro bool   `json:"byNeuro"`
}

// kickGame lines everyone up on numbers. Neuro picks one of them.
func (g *Game) kickGame(ctx context.Context) {
	g.intro(ctx, "kick")
	g.mu.Lock()
	g.tiles = g.alive() // someone may have been kicked by the host during the intro
	lineup := slices.Clone(g.tiles)
	g.mu.Unlock()
	if len(lineup) < 2 {
		return
	}
	pick, byNeuro := askNeuro(ctx, g, "wait",
		func(ctx context.Context) (neurohost.NumberPick, bool) {
			return g.neuro.KickNumber(ctx, len(lineup), g.scale(6*time.Second))
		},
		func() neurohost.NumberPick { return neurohost.NumberPick{Number: 1 + rand.N(len(lineup))} })
	victim := lineup[pick.Number-1]
	g.mu.Lock()
	g.says = pick.Comment
	g.mu.Unlock()
	g.show(ctx, "reveal", 7*time.Second, kickData{pick.Number, victim.ID, victim.Name, victim.Emoji, byNeuro})
	g.settle(ctx, []*Player{victim})
}

type winnerData struct {
	Name  string `json:"name"`
	Emoji string `json:"emoji"`
}

func (g *Game) winner(ctx context.Context) {
	g.mu.Lock()
	g.says, g.showOut = "", false
	g.tiles = g.alive()
	var data winnerData
	if len(g.tiles) > 0 {
		data = winnerData{g.tiles[0].Name, g.tiles[0].Emoji}
	}
	g.mu.Unlock()
	if ctx.Err() != nil || data.Name == "" { // the host kicked everyone
		return
	}
	g.neuro.Tell(ctx, "The show is over. The last one standing is "+data.Name+". Congratulate them!", false)
	g.show(ctx, "winner", 30*time.Second, data)
}

// alive returns a new slice of who is still in. mu must be held.
func (g *Game) alive() []*Player {
	return slices.DeleteFunc(slices.Clone(g.players), func(p *Player) bool { return !p.Alive })
}

// contestants is alive for callers that don't hold mu.
func (g *Game) contestants() []*Player {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.alive()
}

func (g *Game) countAlive() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.alive())
}

// headcount tells Neuro who is left: by name only once there are few.
func (g *Game) headcount() string {
	alive := g.contestants()
	if len(alive) > lastFew {
		return fmt.Sprintf("%d players are still in the show.", len(alive))
	}
	names := make([]string, len(alive))
	for i, p := range alive {
		names[i] = p.Name
	}
	return fmt.Sprintf("Only %d players are left in the show: %s.", len(alive), strings.Join(names, ", "))
}
