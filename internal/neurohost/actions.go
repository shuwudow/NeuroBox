package neurohost

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"

	neuro "github.com/shuwudow/neuro-sdk-go"
)

const (
	maxLine     = 240
	maxQuestion = 160
	maxOption   = 60
)

// The structs below are the whole contract with Neuro: neuro.NewAction turns
// them into JSON schemas and validates what she sends back.

type NumberPick struct {
	Number  int    `json:"number" neuro:"min=1,max=100"`
	Comment string `json:"comment,omitempty"`
}

type Cookie struct {
	Dough       string `json:"dough" neuro:"enum=vanilla|chocolate|gingerbread"`
	Icing       string `json:"icing" neuro:"enum=glaze|buttercream|drizzle"`
	Coloring    string `json:"coloring" neuro:"enum=pink|teal|purple"`
	Decorations string `json:"decorations" neuro:"enum=sprinkles|hearts|stars"`
}

type cookieOrder struct {
	Cookie
	Comment string `json:"comment,omitempty"`
}

type Question struct {
	Question string `json:"question"`
	A        string `json:"a"`
	B        string `json:"b"`
	C        string `json:"c"`
	D        string `json:"d"`
	Answer   string `json:"answer" neuro:"enum=A|B|C|D"`
}

func (q Question) Options() []string { return []string{q.A, q.B, q.C, q.D} }

type reaction struct {
	Text string `json:"text"`
}

type CoinFlip struct {
	Side    string `json:"side" neuro:"enum=heads|tails"`
	Comment string `json:"comment,omitempty"`
}

// Drawing's options are the names of the drawings in internal/game/drawings.go.
type Drawing struct {
	Picture string `json:"picture" neuro:"enum=turtle|cat|rocket|mushroom"`
}

type Verdict struct {
	Verdict string `json:"verdict" neuro:"enum=stay|out"`
	Comment string `json:"comment,omitempty"`
}

type CookiePart struct {
	Name    string   `json:"name"`
	Options []string `json:"options"`
}

// CookieParts reads the options from Cookie's neuro tags, so the website and
// Neuro can never disagree about what is on the menu.
func CookieParts() []CookiePart {
	var parts []CookiePart
	for _, f := range reflect.VisibleFields(reflect.TypeFor[Cookie]()) {
		enum := strings.TrimPrefix(f.Tag.Get("neuro"), "enum=")
		parts = append(parts, CookiePart{Name: f.Tag.Get("json"), Options: strings.Split(enum, "|")})
	}
	return parts
}

// Values lists the chosen option of each part, in CookieParts order.
func (c Cookie) Values() []string {
	return []string{c.Dough, c.Icing, c.Coloring, c.Decorations}
}

// Valid checks a cookie that came from a player instead of the SDK.
func (c Cookie) Valid() bool {
	for i, part := range CookieParts() {
		if !slices.Contains(part.Options, c.Values()[i]) {
			return false
		}
	}
	return true
}

func (h *Host) PickNumber(ctx context.Context, state string) (NumberPick, bool) {
	return decide(ctx, h, neuro.ForceOptions{
		State: state,
		Query: "The players have locked in their guesses. Pick your secret number from 1 to 100. The fifth of them that is furthest away gets buzzed out, so surprise them.",
	}, func(answer func(NumberPick)) ([]neuro.Action, error) {
		a, err := neuro.NewAction("pick_number",
			"Pick your number from 1 to 100. 'comment' is an optional short line shown to the players with the result.",
			func(_ context.Context, p NumberPick) (neuro.Result, func()) {
				p.Comment = CleanText(p.Comment, maxLine)
				return neuro.Success(), func() { answer(p) }
			})
		return []neuro.Action{a}, err
	})
}

func (h *Host) BakeCookie(ctx context.Context, state string) (Cookie, string, bool) {
	order, ok := decide(ctx, h, neuro.ForceOptions{
		State: state,
		Query: "The players have baked cookies trying to guess your taste. Order the cookie you find most appealing. Whoever gets fewer than two parts right is buzzed out.",
	}, func(answer func(cookieOrder)) ([]neuro.Action, error) {
		a, err := neuro.NewAction("order_cookie",
			"Order your favourite cookie: its dough, icing, icing coloring and decorations. 'comment' is an optional short line shown to the players.",
			func(_ context.Context, o cookieOrder) (neuro.Result, func()) {
				o.Comment = CleanText(o.Comment, maxLine)
				return neuro.Success(), func() { answer(o) }
			})
		return []neuro.Action{a}, err
	})
	return order.Cookie, order.Comment, ok
}

func (h *Host) AskQuestion(ctx context.Context, state string) (Question, bool) {
	return decide(ctx, h, neuro.ForceOptions{
		State: state,
		Query: "Write a 'what's on my mind?' question about yourself with four different answers, and mark the one that is true for you. Everyone who guesses wrong gets buzzed out. Do not say the right answer out loud yet.",
	}, func(answer func(Question)) ([]neuro.Action, error) {
		a, err := neuro.NewAction("ask_question",
			"Ask the players a question about what is on your mind. a, b, c and d are the possible answers, 'answer' is the letter of the correct one. Keep the question under 160 characters and each answer under 60.",
			func(_ context.Context, q Question) (neuro.Result, func()) {
				q.Question = CleanText(q.Question, maxQuestion)
				seen := map[string]bool{}
				for _, o := range []*string{&q.A, &q.B, &q.C, &q.D} {
					*o = CleanText(*o, maxOption)
					key := strings.ToLower(*o)
					if key == "" || seen[key] {
						return neuro.Failure("Answers a, b, c and d must all be filled in and different from each other."), nil
					}
					seen[key] = true
				}
				if q.Question == "" {
					return neuro.Failure("The question must not be empty."), nil
				}
				return neuro.SuccessWithMessage("The players have 30 seconds to guess. Keep the answer secret until then."), func() { answer(q) }
			})
		return []neuro.Action{a}, err
	})
}

// React asks for a line about one player's choice. The game has already picked
// the player at random, so she only has to react.
func (h *Host) React(ctx context.Context, state string) (string, bool) {
	r, ok := decide(ctx, h, neuro.ForceOptions{
		State: state,
		Query: "React to this player's choice in one or two playful sentences. Roast them, unless they truly impressed you.",
	}, func(answer func(reaction)) ([]neuro.Action, error) {
		a, err := neuro.NewAction("react_to_choice",
			"Roast or praise the player's choice. 'text' is what you say to them, addressed to them directly.",
			func(_ context.Context, r reaction) (neuro.Result, func()) {
				r.Text = CleanText(r.Text, maxLine)
				if r.Text == "" {
					return neuro.Failure("'text' must not be empty."), nil
				}
				return neuro.Success(), func() { answer(r) }
			})
		return []neuro.Action{a}, err
	})
	return r.Text, ok
}

// FlipCoin decides which half of the buzzed out players comes back.
func (h *Host) FlipCoin(ctx context.Context, state string) (CoinFlip, bool) {
	return decide(ctx, h, neuro.ForceOptions{
		State: state,
		Query: "Too many players were buzzed out, so each of them has called heads or tails. You decide how the coin lands. Those who called it right come back.",
	}, func(answer func(CoinFlip)) ([]neuro.Action, error) {
		a, err := neuro.NewAction("flip_coin",
			"Decide how the coin lands. 'comment' is an optional short line shown to the players with the result.",
			func(_ context.Context, c CoinFlip) (neuro.Result, func()) {
				c.Comment = CleanText(c.Comment, maxLine)
				return neuro.Success(), func() { answer(c) }
			})
		return []neuro.Action{a}, err
	})
}

// ChooseDrawing lets her pick what to draw, except for what she drew before.
func (h *Host) ChooseDrawing(ctx context.Context, state string, drawn []string) (string, bool) {
	d, ok := decide(ctx, h, neuro.ForceOptions{
		State: state,
		Query: "Choose what you want to draw. The players see your drawing and have to guess what it is. Do not say what it is out loud.",
	}, func(answer func(Drawing)) ([]neuro.Action, error) {
		a, err := neuro.NewAction("draw_picture", "Choose the picture you draw for the players.",
			func(_ context.Context, d Drawing) (neuro.Result, func()) {
				if slices.Contains(drawn, d.Picture) {
					return neuro.Failure("You can't draw the same picture twice in one show. You already drew: " + strings.Join(drawn, ", ") + ". Choose another one."), nil
				}
				return neuro.SuccessWithMessage("The players have 30 seconds to guess what you drew. Keep it secret until then."), func() { answer(d) }
			})
		return []neuro.Action{a}, err
	})
	return d.Picture, ok
}

// KickNumber lets her kick one of the players standing on 1 to players. She
// only gets the count, so a big crowd doesn't flood her context.
//
// The highest number is only known now, so this action has a handwritten schema
// instead of one from NewAction's struct tags.
func (h *Host) KickNumber(ctx context.Context, players int, suspense time.Duration) (NumberPick, bool) {
	h.Tell(ctx, fmt.Sprintf("%d players are lined up on numbers 1 to %d. You are about to kick one of them out of the show. "+
		"Keep them in suspense, then use kick_player.", players, players), false)
	return decideWithin(ctx, h, suspense, neuro.ForceOptions{
		Query: fmt.Sprintf("Time to choose who you kick. Pick a number from 1 to %d.", players),
	}, func(answer func(NumberPick)) ([]neuro.Action, error) {
		return []neuro.Action{{
			Name:        "kick_player",
			Description: "Kick the player standing on this number out of the show. 'comment' is an optional short line shown to the players.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"number":  map[string]any{"type": "integer", "minimum": 1, "maximum": players},
					"comment": map[string]any{"type": "string"},
				},
				"required": []string{"number"},
			},
			Handle: func(_ context.Context, data json.RawMessage) (neuro.Result, func()) {
				var p NumberPick
				if json.Unmarshal(data, &p) != nil || p.Number < 1 || p.Number > players {
					return neuro.Failure(fmt.Sprintf("'number' must be a whole number from 1 to %d.", players)), nil
				}
				p.Comment = CleanText(p.Comment, maxLine)
				return neuro.Success(), func() { answer(p) }
			},
		}}, nil
	})
}

// Judge asks for the deciding vote about one player.
func (h *Host) Judge(ctx context.Context, state string) (Verdict, bool) {
	return decide(ctx, h, neuro.ForceOptions{
		State: state,
		Query: "The vote is split, so your word decides. Does this player stay in the show, or are they out?",
	}, func(answer func(Verdict)) ([]neuro.Action, error) {
		a, err := neuro.NewAction("judge_player",
			"Decide if the player stays or is out. 'comment' is an optional short line shown to the players.",
			func(_ context.Context, v Verdict) (neuro.Result, func()) {
				v.Comment = CleanText(v.Comment, maxLine)
				return neuro.Success(), func() { answer(v) }
			})
		return []neuro.Action{a}, err
	})
}

// CleanText flattens whitespace, drops invisible characters and caps the length.
func CleanText(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	runes := []rune(strings.Join(strings.Fields(s), " "))
	if len(runes) > limit {
		return strings.TrimSpace(string(runes[:limit-1])) + "…"
	}
	return string(runes)
}
