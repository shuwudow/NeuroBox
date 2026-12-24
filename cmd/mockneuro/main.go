// Command mockneuro runs the fake Neuro by itself, for a game in a container.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/shuwudow/NeuroBox/internal/mockneuro"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8000", "address to listen on")
	bad := flag.Float64("bad-data", 0.2, "how often she sends invalid data, 0 to 1")
	flag.Parse()

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Mock Neuro is listening on ws://%s", listener.Addr())
	log.Fatal(http.Serve(listener, &mockneuro.Server{
		MinDelay: time.Second,
		MaxDelay: 4 * time.Second,
		BadData:  *bad,
		OnMessage: func(command string, data json.RawMessage) {
			log.Printf("game: %s %s", command, data)
		},
	}))
}
