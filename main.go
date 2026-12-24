// NeuroBox is a gameshow where Neuro's choices decide who gets buzzed out.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/shuwudow/NeuroBox/internal/game"
	"github.com/shuwudow/NeuroBox/internal/mockneuro"
	"github.com/shuwudow/NeuroBox/internal/neurohost"
)

//go:embed web
var web embed.FS

const neuroURL = "NEURO_SDK_WS_URL" // read by neuro-sdk-go

func main() {
	addr := flag.String("addr", env("NEUROBOX_ADDR", "localhost:8080"), "address the website listens on")
	bots := flag.Int("bots", envInt("NEUROBOX_BOTS", 9), "number of bots")
	pace := flag.Float64("pace", 1, "timer multiplier, e.g. 0.3 for a quick run-through")
	mock := flag.Bool("mock", env("NEUROBOX_MOCK", "") != "", "play with a built-in fake Neuro instead of connecting to one")
	bad := flag.Float64("mock-bad-data", 0.2, "how often the fake Neuro sends invalid data, 0 to 1")
	games := flag.String("games", env("NEUROBOX_GAMES", ""), "start with these minigames, in this order: "+strings.Join(game.Minigames(), ", ")+" (then random ones follow)")
	flag.Parse()
	order := words(*games)
	for _, name := range order {
		if !slices.Contains(game.Minigames(), name) {
			log.Fatalf("unknown minigame %q, use some of: %s", name, strings.Join(game.Minigames(), ", "))
		}
	}
	if *bots < 0 || *pace <= 0 {
		log.Fatal("-bots must not be negative and -pace must be above 0")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *mock {
		startMock(*bad)
	} else if os.Getenv(neuroURL) == "" {
		os.Setenv(neuroURL, "ws://localhost:8000")
	}
	log.Printf("neuro: using %s", os.Getenv(neuroURL))

	host := &neurohost.Host{Timeout: time.Duration(envInt("NEUROBOX_NEURO_TIMEOUT", 60)) * time.Second}
	g := game.New(game.Config{
		Bots:       *bots,
		MaxPlayers: envInt("NEUROBOX_MAX_PLAYERS", 300) + *bots,
		HostKey:    env("NEUROBOX_HOST_KEY", ""),
		Blocked:    words(env("NEUROBOX_BLOCKED_WORDS", "")),
		Games:      order,
		Pace:       *pace,
	}, host)
	sockets := game.NewServer(g)

	neuroDone := make(chan struct{})
	go func() { host.Run(ctx); close(neuroDone) }()
	go g.Run(ctx)
	go sockets.Run(ctx)

	files, err := fs.Sub(web, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(files))
	mux.Handle("/ws", sockets)

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("%v (is something else using this port? try -addr localhost:8081)", err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	log.Printf("NeuroBox is running, open http://localhost:%s", port)

	server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	_ = server.Close()
	<-neuroDone // lets the SDK unregister actions and say goodbye
}

func startMock(badData float64) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	os.Setenv(neuroURL, "ws://"+listener.Addr().String())
	go http.Serve(listener, &mockneuro.Server{MinDelay: time.Second, MaxDelay: 4 * time.Second, BadData: badData})
}

// words splits a list separated by spaces or commas.
func words(s string) []string {
	return strings.Fields(strings.ToLower(strings.ReplaceAll(s, ",", " ")))
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func envInt(name string, fallback int) int {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		log.Fatalf("%s must be a whole number, got %q", name, v)
	}
	return n
}
