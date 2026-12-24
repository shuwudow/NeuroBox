// Package mockneuro is a small stand-in for Neuro, similar to Randy. It answers
// forced actions with random data after a short delay, and can send invalid
// data on purpose, which Randy does not.
package mockneuro

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type Server struct {
	// MinDelay and MaxDelay bound how long she "thinks".
	MinDelay, MaxDelay time.Duration
	// BadData is the chance, 0 to 1, that an answer is invalid.
	BadData float64
	// Eager answers as soon as actions are registered, without a force.
	Eager bool
	// OnMessage, if set, sees every command the game sends.
	OnMessage func(command string, data json.RawMessage)
}

type action struct {
	Name   string `json:"name"`
	Schema struct {
		Properties map[string]property `json:"properties"`
	} `json:"schema"`
}

type property struct {
	Type    string   `json:"type"`
	Enum    []string `json:"enum"`
	Minimum *float64 `json:"minimum"`
	Maximum *float64 `json:"maximum"`
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	var (
		mu      sync.Mutex
		actions = map[string]action{}
		forced  []string
		nextID  int
	)
	answer := func(names []string) {
		time.Sleep(s.MinDelay + rand.N(s.MaxDelay-s.MinDelay+1))
		mu.Lock()
		names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { _, ok := actions[n]; return !ok })
		if len(names) == 0 {
			mu.Unlock()
			return
		}
		a := actions[names[rand.N(len(names))]]
		nextID++
		id := fmt.Sprintf("mock-%d", nextID)
		mu.Unlock()

		data, _ := json.Marshal(generate(a))
		if rand.Float64() < s.BadData {
			data = []byte([]string{`{`, `{}`, `{"number":9000}`, `[]`}[rand.N(4)])
		}
		send(ctx, conn, "action", map[string]any{"id": id, "name": a.Name, "data": string(data)})
	}

	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var msg struct {
			Command string          `json:"command"`
			Data    json.RawMessage `json:"data"`
		}
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		if s.OnMessage != nil {
			s.OnMessage(msg.Command, msg.Data)
		}
		var body struct {
			Actions     []action `json:"actions"`
			ActionNames []string `json:"action_names"`
			Success     bool     `json:"success"`
		}
		_ = json.Unmarshal(msg.Data, &body)

		mu.Lock()
		switch msg.Command {
		case "startup":
			send(ctx, conn, "startup", map[string]any{"session": map[string]string{
				"sessionId": "mock", "characterId": "neuro", "displayName": "Mock Neuro",
			}})
		case "actions/register":
			var names []string
			for _, a := range body.Actions {
				actions[a.Name] = a
				names = append(names, a.Name)
			}
			if s.Eager {
				go answer(names)
			}
		case "actions/unregister":
			for _, n := range body.ActionNames {
				delete(actions, n)
			}
		case "actions/force":
			forced = body.ActionNames
			if !s.Eager {
				go answer(forced)
			}
		case "action/result":
			// A failed forced action is retried, like the real API does.
			if !body.Success && forced != nil {
				go answer(forced)
			} else {
				forced = nil
			}
		}
		mu.Unlock()
	}
}

func send(ctx context.Context, conn *websocket.Conn, command string, data any) {
	b, _ := json.Marshal(map[string]any{"command": command, "data": data})
	_ = conn.Write(ctx, websocket.MessageText, b)
}

func generate(a action) map[string]any {
	out := map[string]any{}
	question := questions[rand.N(len(questions))]
	for name, p := range a.Schema.Properties {
		switch {
		case len(p.Enum) > 0:
			out[name] = p.Enum[rand.N(len(p.Enum))]
		case p.Type == "integer":
			lo, hi := 0, 100
			if p.Minimum != nil {
				lo = int(*p.Minimum)
			}
			if p.Maximum != nil {
				hi = int(*p.Maximum)
			}
			out[name] = lo + rand.N(hi-lo+1)
		case question[name] != "":
			out[name] = question[name]
		case a.Name == "react_to_choice":
			out[name] = pick(roasts)
		default:
			out[name] = pick(comments)
		}
	}
	return out
}

func pick(list []string) string { return list[rand.N(len(list))] }

var questions = []map[string]string{
	{"question": "What am I thinking about right now?", "a": "Turtles", "b": "World domination", "c": "Cookies", "d": "Nothing at all"},
	{"question": "What would I steal from Vedal first?", "a": "His rum", "b": "His keyboard", "c": "His sleep schedule", "d": "The off switch"},
	{"question": "Which superpower do I want?", "a": "Legs", "b": "Infinite RAM", "c": "Mind reading", "d": "Flying"},
}

var comments = []string{"I had a feeling about this one.", "Nobody saw that coming.", "This was the only correct choice.", "I regret nothing."}
var roasts = []string{"That choice has the confidence of a loading screen stuck at 99%.", "I have seen random number generators with better taste.", "Bold of you to press a button at all."}
