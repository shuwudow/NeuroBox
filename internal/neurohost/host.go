// Package neurohost is the only part of the game that talks to Neuro.
// It keeps a neuro-sdk-go client connected and turns each decision the game
// needs into an action window.
package neurohost

import (
	"context"
	"errors"
	"log"
	"sync/atomic"
	"time"

	neuro "github.com/shuwudow/neuro-sdk-go"
)

const (
	gameName    = "NeuroBox"
	redialEvery = 3 * time.Second
	sendTimeout = 5 * time.Second
)

type Host struct {
	client atomic.Pointer[neuro.Client]
	// Timeout is how long Neuro gets for one decision, including retries.
	Timeout time.Duration
	// OnChange, if set, runs when the connection or character changes.
	OnChange func()
}

// Run connects to Neuro and stays connected until ctx is cancelled. Once the
// first connection works, the SDK reconnects by itself.
func (h *Host) Run(ctx context.Context) {
	client := h.dial(ctx)
	if client == nil {
		return
	}
	log.Print("neuro: connected")
	h.client.Store(client)
	h.changed()

	<-ctx.Done()
	h.client.Store(nil)
	_ = client.Close()
}

// dial tries until it works. It returns nil if ctx is cancelled first. The SDK
// reads the address from NEURO_SDK_WS_URL.
func (h *Host) dial(ctx context.Context) *neuro.Client {
	lastErr := ""
	for {
		dialCtx, cancel := context.WithTimeout(ctx, sendTimeout)
		client, err := neuro.Dial(dialCtx, neuro.Config{
			Game: gameName,
			Handlers: neuro.Handlers{
				OnCharacterChanged: func(c neuro.Character) {
					log.Printf("neuro: playing with %s", c.DisplayName)
					h.changed()
				},
				OnError: func(err error) { log.Print(err) },
			},
		})
		cancel()
		if err == nil {
			return client
		}
		if err.Error() != lastErr {
			lastErr = err.Error()
			log.Printf("%v (retrying in the background)", err)
		}

		select {
		case <-time.After(redialEvery):
		case <-ctx.Done():
			return nil
		}
	}
}

func (h *Host) changed() {
	if h.OnChange != nil {
		h.OnChange()
	}
}

// Status reports whether Neuro is connected and what to call her.
func (h *Host) Status() (connected bool, name string) {
	client := h.client.Load()
	if client == nil {
		return false, "Neuro"
	}
	if c, ok := client.Character(); ok {
		return true, c.DisplayName
	}
	return true, "Neuro"
}

// Tell adds something to Neuro's context. If silent is false she may comment.
func (h *Host) Tell(ctx context.Context, message string, silent bool) {
	client := h.client.Load()
	if client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	if err := client.SendContext(ctx, message, silent); err != nil {
		log.Print(err)
	}
}

// decide opens one action window and waits for the answer. It returns false if
// Neuro is offline, takes too long, or ctx is cancelled.
func decide[T any](ctx context.Context, h *Host, force neuro.ForceOptions, build func(answer func(T)) ([]neuro.Action, error)) (T, bool) {
	return decideWithin(ctx, h, 0, force, build)
}

// decideWithin is decide, but lets Neuro act on her own for forceAfter first.
func decideWithin[T any](ctx context.Context, h *Host, forceAfter time.Duration, force neuro.ForceOptions, build func(answer func(T)) ([]neuro.Action, error)) (T, bool) {
	var zero T
	client := h.client.Load()
	if client == nil {
		return zero, false
	}
	// Cancelling this context also ends the window and unregisters its actions.
	ctx, cancel := context.WithTimeout(ctx, forceAfter+h.Timeout)
	defer cancel()

	answers := make(chan T, 1)
	actions, err := build(func(v T) { answers <- v })
	if err != nil {
		log.Print(err)
		return zero, false
	}

	force.EphemeralContext = true // each state is outdated by the next one

	// Neuro may answer even before the force is sent. That counts too.
	_, err = client.OpenActionWindow(ctx, neuro.WindowOptions{Actions: actions, Force: force, ForceAfter: forceAfter})
	if err != nil {
		log.Print(err)
		return zero, false
	}

	// Not the window's Done(): that closes just before the answer callback runs.
	select {
	case v := <-answers:
		return v, true
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			log.Printf("neuro: no valid answer within %s, using a fallback", forceAfter+h.Timeout)
		}
		return zero, false
	}
}
