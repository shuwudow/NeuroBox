# NeuroBox

A small party game for Neuro-sama, built to show off [neuro-sdk-go](third_party/neuro-sdk-go).
It plays like a gameshow: every minigame buzzes players out until one is left, and Neuro's choices decide who.
This is a prototype. Emojis and beeps stand in for real art and sound.

The minigames come up in random order:

- **Cookie:** bake the cookie she is about to order. It rides a conveyor belt, and each machine drops the part you choose. You need at least 2 of 4 parts right. Afterwards she reacts to one random player's cookie.
- **Mind reading:** Neuro writes a question about herself with answers A to D. Wrong answers are out.
- **Number:** type a number from 1 to 100, or let RNG pick one. The furthest fifth is out (at least one player), and everyone tied at the limit goes too. This one comes up at most once per show.
- **Drawing:** Neuro chooses one of four hardcoded pictures and the game draws it. You have 30 seconds to recognise it.
- **Who should I kick?** Everyone stands on a number and Neuro picks one. She only gets the number of players, not their names. She has 6 seconds to tease them or choose on her own before the game forces her to.
- **Tic tac toe:** one against one. Losers are out, a draw saves both. With an odd number of players one has no opponent, so the losers vote on whether they stay. Neuro decides a tie.

The show goes on until one player is left. If nobody is buzzed out two minigames in a row, "Who should I kick?" comes next, so a show can't get stuck.

**Too many out?** If more than 8 players started a minigame and more than half of them are buzzed out, those players call heads or tails and Neuro decides the coin. It repeats until less than two thirds of the starters are out. If everybody fails, everybody stays.

You only see the minigame while you choose. Then the view zooms out to the grid of everyone still in.
Nine bots play along with random choices. People join from a browser with just a nickname.

## Run it

Get the code first:

```
git clone https://github.com/shuwudow/NeuroBox.git
cd NeuroBox
```

Neuro (or Randy) should be listening on port 8000 of your computer. If she isn't there yet, the game keeps retrying, and dice decide in her place.

**Docker:** run this in the NeuroBox folder. On Windows and Mac, start Docker Desktop first. On Linux, Docker Engine with the Compose plugin is enough, but see [Docker on Linux](#docker-on-linux). The first start takes longer because it downloads and builds everything.

```
docker compose up --build
```

**Go** (1.27.1 or newer), without Docker:

```
go run .
```

Then open http://localhost:8080, join, and press **Start the show**. The log says `neuro: connected` once the game has found Neuro. Ctrl+C stops the game.

**VS Code:** instead of cloning, install the Dev Containers extension, make sure Docker is running, run "Dev Containers: Clone Repository in Container Volume" and pick this repository. The game starts by itself and opens in your browser.

### Without Neuro

The built-in fake Neuro answers at random after a short delay and sometimes sends invalid data on purpose.

- **With Go:** `go run . -mock`
- **With Docker only:** set `NEUROBOX_MOCK=1` in `.env` (see below).
- **As a separate program**, like the real Neuro: run `go run ./cmd/mockneuro` and start the game in another terminal. It listens on `127.0.0.1:8000`, and `-addr 127.0.0.1:8001` changes that. If the game runs in Docker on Linux, use `go run ./cmd/mockneuro -addr 0.0.0.0:8000`.

### Neuro on another port

Copy `.env.example` to a new file named `.env`, remove the `#` in front of the address, change it and start again:

```
NEURO_SDK_WS_URL=ws://host.docker.internal:8001
```

- Keep `host.docker.internal`: inside a container, `localhost` is the container itself.
- Docker Compose and the VS Code dev container read `.env`. A plain `go run .` doesn't, so set the variable in your terminal instead, for example to `ws://localhost:8001`.
- If port 8080 is taken, `NEUROBOX_PORT=9090` moves the website to http://localhost:9090 with Docker Compose. The log keeps saying 8080, which is the port inside the container.

### Docker on Linux

With plain Docker Engine, the container can't reach a server that only listens on `127.0.0.1`. If Neuro's server listens on `0.0.0.0`, as Randy does, or on Docker's bridge address (usually `172.17.0.1`), `docker compose up --build` works as it is. If it still can't connect, check whether a firewall blocks the port for Docker.

If Neuro's server only listens on `127.0.0.1`, give the container the network of your computer instead of using Compose:

```
docker build -t neurobox .
docker run --rm --network host -e NEUROBOX_ADDR=localhost:8080 -e NEURO_SDK_WS_URL=ws://localhost:8000 neurobox
```

Or run the game without Docker: `go run .`

## Settings

All of these can go into `.env` when you use Docker Compose, unless they say "without Docker".

| Variable | Default | Meaning |
| --- | --- | --- |
| `NEURO_SDK_WS_URL` | `ws://localhost:8000`, or `ws://host.docker.internal:8000` in containers | Where Neuro listens |
| `NEUROBOX_ADDR` | `localhost:8080` | Address the website listens on (without Docker) |
| `NEUROBOX_BOTS` | `9` | Number of bots |
| `NEUROBOX_GAMES` | empty | Minigames to start with, in this order: `cookie`, `mind`, `number`, `draw`, `kick`, `tictactoe`. After them, or if empty, they are random |
| `NEUROBOX_NEURO_TIMEOUT` | `60` | Seconds Neuro gets for one decision |
| `NEUROBOX_MOCK` | empty | Any value turns on the fake Neuro |
| `NEUROBOX_HOST_KEY` | empty | If set, only pages opened as `/#host=KEY` get the start, skip and kick buttons |
| `NEUROBOX_BLOCKED_WORDS` | empty | Words not allowed in nicknames, separated by spaces |
| `NEUROBOX_MAX_PLAYERS` | `300` | Most people allowed in the room (without Docker) |
| `NEUROBOX_BIND`, `NEUROBOX_PORT` | `127.0.0.1`, `8080` | Where Docker Compose publishes the website |

`go run . -pace 0.3` shortens every timer for a quick run-through.
`go run . -mock -games kick,tictactoe` starts with these minigames, which is handy for testing one.

**On stream:** open the page as `/#stream` to hide the buttons and the placeholder robot, which leaves the bottom right corner free for Neuro. Use `/#stream&host=KEY` if you set a host key.

**Skip ahead:** bots that still have to choose do so at once and the show moves on. In tic tac toe, people can finish their match. Skipping again while only people have to move ends those matches as draws.

**Invincible:** a player named "invincible" never gets buzzed out, so they win every show they start in.

**Host tricks:** click a tile on the grid to kick that player.

**Letting other people in:** set `NEUROBOX_HOST_KEY` and `NEUROBOX_BLOCKED_WORDS` first, because nicknames reach Neuro and the stream. With Docker Compose, also set `NEUROBOX_BIND=0.0.0.0`.

## Where things are

- `internal/neurohost` is the only code that talks to Neuro. `actions.go` holds her actions, `host.go` the connection and action windows.
- `internal/game` holds the room, the minigames, who gets buzzed out, and the browser connection.
- `internal/mockneuro` is the fake Neuro.
- `web` is the website, built into the program.

Run the tests with `go test ./internal/...`.
