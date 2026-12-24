"use strict";

const $ = (id) => document.getElementById(id);
const palette = ["#ff8fab", "#ffd166", "#7ee0c3", "#8ecbff", "#c9a7ff", "#ffab73"];

// Player and Neuro text always goes in as text, never as HTML.
function el(tag, props = {}, ...children) {
  const node = Object.assign(document.createElement(tag), props);
  node.append(...children);
  return node;
}

// ---- connection ----

// Per tab, so several players can be tested in one browser. A refresh keeps the seat.
let token = sessionStorage.getItem("token");
if (!token) {
  token = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, "0")).join("");
  sessionStorage.setItem("token", token);
}
// #host=KEY unlocks the host buttons, #stream leaves Neuro's corner empty. Join them with &.
const hash = new URLSearchParams(location.hash.slice(1));
document.body.classList.toggle("stream", hash.has("stream"));

let socket;
let state = null;
let endsAt = 0;

function connect() {
  socket = new WebSocket(`${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/ws`);
  socket.onopen = () => {
    if (hash.has("host")) send({ type: "host", key: hash.get("host") });
    const name = sessionStorage.getItem("name");
    if (name) send({ type: "join", name, token });
  };
  socket.onmessage = (event) => {
    const msg = JSON.parse(event.data);
    if (msg.type === "error") return toast(msg.message);
    state = msg;
    const match = msg.you?.match; // tic tac toe has a clock per move
    const left = match?.yours ? match.leftMs : msg.leftMs;
    endsAt = left < 0 ? 0 : Date.now() + left;
    render();
  };
  socket.onclose = () => {
    toast("Connection lost, reconnecting…");
    setTimeout(connect, 1500);
  };
}

function send(msg) {
  if (socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify(msg));
}

function choose(value) {
  send({ type: "choose", phase: state.phase, value });
  sound.lock();
}

let toastTimer;
function toast(text) {
  $("toast").textContent = text;
  $("toast").hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => ($("toast").hidden = true), 4000);
}

// ---- sound ----
// Simple beeps until there is real audio. Browsers allow them after a click.

let muted = localStorage.getItem("muted") === "yes";
let audio;
function tone(frequency, seconds, type = "square", delay = 0, volume = 0.06) {
  if (muted || !audio) return;
  const at = audio.currentTime + delay;
  const osc = audio.createOscillator();
  const gain = audio.createGain();
  osc.type = type;
  osc.frequency.value = frequency;
  gain.gain.setValueAtTime(volume, at);
  gain.gain.exponentialRampToValueAtTime(0.0001, at + seconds);
  osc.connect(gain).connect(audio.destination);
  osc.start(at);
  osc.stop(at + seconds);
}
const sound = {
  lock: () => { tone(520, 0.12); tone(780, 0.2, "square", 0.1); },
  buzz: () => { tone(95, 0.45, "sawtooth", 0, 0.12); tone(101, 0.45, "sawtooth", 0, 0.12); },
  tick: () => tone(900, 0.05),
  heart: () => { tone(60, 0.2, "sine", 0, 0.3); tone(50, 0.25, "sine", 0.22, 0.3); },
  title: () => [330, 415, 494, 659].forEach((f, i) => tone(f, 0.25, "square", i * 0.11)),
  reveal: () => { tone(392, 0.15); tone(784, 0.5, "square", 0.14); },
  clunk: () => { tone(180, 0.1); tone(120, 0.14, "square", 0.08); },
  win: () => [523, 659, 784, 1047, 784, 1047].forEach((f, i) => tone(f, 0.35, "square", i * 0.15)),
};
document.addEventListener("pointerdown", () => { audio ??= new AudioContext(); audio.resume(); });
function showMute() { $("mute").textContent = muted ? "Sound is off" : "Sound is on"; }
$("mute").onclick = () => {
  muted = !muted;
  localStorage.setItem("muted", muted ? "yes" : "no");
  showMute();
};
showMute();

// Only for markup built from constants in these files.
function svg(markup) {
  const box = document.createElement("template");
  box.innerHTML = markup;
  return box.content.firstElementChild;
}

// ---- the frame around the screen ----

function gear(teeth, color, className) {
  const tooth = (_, i) => `<rect x="44" y="1" width="12" height="16" rx="3" transform="rotate(${(i * 360) / teeth} 50 50)"/>`;
  return svg(`<svg viewBox="0 0 100 100" class="gear ${className}" fill="${color}">${Array.from({ length: teeth }, tooth).join("")}
    <path fill-rule="evenodd" d="M50 11a39 39 0 1 0 .1 0ZM50 34a16 16 0 1 1-.1 0Z"/><circle cx="50" cy="50" r="27" fill="none" stroke="rgb(0 0 0 / 18%)" stroke-width="4"/></svg>`);
}
$("gears").append(gear(12, "#ffc83d", "g1"), gear(9, "#1cb5a8", "g2"), gear(12, "#c9a7ff", "g3"), gear(9, "#ffc83d", "g4"), gear(12, "#1cb5a8", "g5"));

// ---- the grid ----

const tiles = new Map(); // player id -> element

const maxTile = 150;

// Rows hold equal numbers of tiles, give or take one, and share the same width.
// So there are never empty squares, whatever the number of players. A small
// group stays small and sits in the middle.
function layout() {
  const live = [...tiles.values()].filter((t) => !t.classList.contains("gone"));
  const width = $("board").clientWidth;
  const height = $("board").clientHeight;
  if (!live.length || !width || !height) return;
  let rows = 1;
  let size = 0;
  for (let r = 1; r <= live.length; r++) {
    const s = Math.min(width / Math.ceil(live.length / r), height / r);
    if (s > size) [rows, size] = [r, s];
  }
  const perRow = Math.ceil(live.length / rows);
  const h = Math.min(height / rows, maxTile);
  const total = Math.min(width, perRow * Math.min(maxTile, h * 1.5));
  const left = (width - total) / 2;
  const top = (height - rows * h) / 2;
  size = Math.min(size, maxTile);
  const gap = Math.max(2, Math.min(12, size * 0.07));
  $("board").classList.toggle("roomy", size > 104);
  let i = 0;
  for (let r = 0; r < rows; r++) {
    const count = Math.floor((live.length * (r + 1)) / rows) - Math.floor((live.length * r) / rows);
    for (let c = 0; c < count; c++) {
      const w = total / count;
      const style = live[i++].style;
      style.left = `${left + c * w + gap / 2}px`;
      style.top = `${top + r * h + gap / 2}px`;
      style.width = `${w - gap}px`;
      style.height = `${h - gap}px`;
      style.setProperty("--size", `${Math.min(w, h) - gap}px`);
    }
  }
}
new ResizeObserver(layout).observe($("board"));

function newTile(p) {
  const node = el("div", { className: "tile gone" },
    el("span", { className: "face-emoji", textContent: p.emoji }), el("span", { className: "name", textContent: p.name }), el("span", { className: "tag" }), el("span", { className: "seat" }));
  node.style.setProperty("--c", palette[p.id % palette.length]);
  node.title = p.name;
  node.onclick = () => {
    if (state.host && !(state.you && state.you.id === p.id) && confirm(`Kick ${p.name}?`)) send({ type: "kick", id: p.id });
  };
  $("board").append(node);
  return node;
}

let buzzTimers = [];

function updateBoard(newPhase) {
  const seen = new Set();
  let changed = false;
  for (const p of state.tiles) {
    seen.add(p.id);
    let node = tiles.get(p.id);
    if (!node) {
      tiles.set(p.id, (node = newTile(p)));
      changed = true;
    }
    node.classList.toggle("me", !!state.you && p.id === state.you.id);
    node.classList.toggle("choosing", !!p.turn);
    node.classList.toggle("picked", !!p.picked);
    if (state.phase !== "buzz") node.classList.toggle("buzzed", !!p.out);
    node.classList.toggle("away", !!p.away);
    node.querySelector(".tag").textContent = p.tag || "";
    node.querySelector(".seat").textContent = p.seat || "";
  }
  for (const [id, node] of tiles) {
    if (seen.has(id)) continue;
    tiles.delete(id);
    node.classList.add("gone");
    setTimeout(() => node.remove(), 500);
    changed = true;
  }
  if (changed) {
    // New tiles start shrunk at their place, then pop in.
    const fresh = [...tiles.values()].filter((n) => n.classList.contains("gone"));
    for (const n of fresh) n.classList.remove("gone");
    layout();
    for (const n of fresh) n.animate([{ transform: "scale(0)" }, { transform: "scale(1)" }], { duration: 300 });
  }
  $("board").classList.toggle("picking", state.accepting || (state.phase === "wait" && state.game !== "kick"));
  if (newPhase) buzzers();
}

// Buzz the losers out one by one, faster when there are many.
function buzzers() {
  buzzTimers.forEach(clearTimeout);
  const saved = state.phase === "back" ? state.data.saved || [] : [];
  for (const [id, node] of tiles) {
    node.classList.toggle("saved", saved.includes(id));
    node.classList.remove("buzzing", "spot");
  }
  if (saved.length) sound.reveal();
  if (state.phase !== "buzz") return;

  const out = (state.data.out || []).toSorted(() => Math.random() - 0.5);
  for (const p of state.tiles) tiles.get(p.id).classList.toggle("buzzed", !!p.out && !out.includes(p.id));
  const step = Math.min(420, 3800 / out.length);
  let lastSound = -1000;
  buzzTimers = out.map((id, i) => {
    const at = 900 + i * step;
    const audible = at - lastSound > 120;
    if (audible) lastSound = at;
    return setTimeout(() => {
      tiles.get(id)?.classList.add("buzzed", "buzzing");
      if (audible) sound.buzz();
      if (state.you && id === state.you.id && navigator.userActivation?.hasBeenActive && navigator.vibrate) navigator.vibrate(400);
    }, at);
  });
}

// ---- suspense ----
// Some results take a moment to land. Until then, nothing else on the page may
// give them away.

let landed = true;
let ticker; // one repeating effect at a time, stopped when the phase changes

function every(ms, step) {
  clearInterval(ticker);
  ticker = setInterval(step, ms);
}

function land() {
  clearInterval(ticker);
  landed = true;
  sound.reveal();
  renderText();
}

function spotlight(id) {
  for (const [other, node] of tiles) node.classList.toggle("spot", other === id);
}

function roam() {
  const ids = [...tiles.keys()];
  spotlight(ids[Math.floor(Math.random() * ids.length)]);
  sound.tick();
}

// ---- up close: one minigame at a time ----
// Each scene builds its content once per phase and may return a function that
// refreshes it, so updates never wipe what the player is still choosing.

const focusOn = (...nodes) => $("focus").replaceChildren(el("div", { className: "card" }, ...nodes));
const big = (text) => el("p", { className: "big slam", textContent: text });
const rule = (text) => el("p", { className: "rule", textContent: text });

const games = {
  cookie: { title: "Bake her favourite", rule: "Neuro is about to order a cookie. Get at least 2 of its 4 parts right, or you are out." },
  mind: { title: "What's on her mind?", rule: "Neuro writes a question about herself. Answer wrong and you are out." },
  number: { title: "Read her number", rule: "Neuro picks a number from 1 to 100. The furthest fifth is out, and ties at the limit all go." },
  draw: { title: "Guess what she drew", rule: "You have 30 seconds and as many guesses as you like." },
  kick: { title: "Hmm, who should I kick?", rule: "Everyone stands on a number. Neuro picks one." },
  tictactoe: { title: "Tic tac toe", rule: "One against one. Losers are out, a draw saves you both." },
};

const plays = {
  cookie: bakery,
  mind(d) { focusOn(options(d)); },
  number: pickNumber,
  draw(d) {
    const nodes = [drawing(d.strokes, true)];
    if (state.you?.turn) {
      const guess = el("input", { type: "text", maxLength: 30, autocomplete: "off", ariaLabel: "Your guess", placeholder: "What is it?" });
      const form = el("form", { className: "line" }, guess, el("button", { textContent: "Guess" }));
      form.onsubmit = (e) => {
        e.preventDefault();
        if (guess.value.trim()) send({ type: "choose", phase: state.phase, value: guess.value });
        guess.value = "";
        guess.focus();
      };
      nodes.push(form);
    }
    focusOn(...nodes);
  },
  tictactoe() { return state.you?.turn ? ownMatch() : allMatches(); },
  coin() {
    focusOn(el("div", { className: "sides" }, ...["heads", "tails"].map((side) => {
      const button = el("button", { type: "button", className: "side" }, coinFace(side), side);
      button.onclick = () => choose(side);
      return button;
    })));
  },
  vote(d) {
    const stay = el("button", { type: "button", className: "go", textContent: "Let them stay" });
    const out = el("button", { type: "button", className: "go bad", textContent: "Kick them out" });
    stay.onclick = () => choose("stay");
    out.onclick = () => choose("out");
    focusOn(el("p", { className: "defendant", textContent: d.emoji }), rule(d.name), el("div", { className: "line" }, stay, out));
  },
};

function pickNumber() {
  const number = el("input", { type: "text", inputMode: "numeric", maxLength: 3, autocomplete: "off", ariaLabel: "Your number, 1 to 100", placeholder: "?" });
  const lock = el("button", { className: "go", textContent: "Lock it in", disabled: true });
  const rng = el("button", { type: "button", className: "go dice", textContent: "🎲 RNG", title: "Roll a random number" });
  const check = () => (lock.disabled = !(/^\d+$/.test(number.value) && number.value >= 1 && number.value <= 100));
  number.oninput = () => {
    number.value = number.value.replace(/\D/g, "");
    check();
  };
  rng.onclick = () => {
    let spins = 0;
    lock.disabled = rng.disabled = true;
    every(50, () => {
      number.value = 1 + Math.floor(Math.random() * 100);
      sound.tick();
      if (++spins < 10) return;
      clearInterval(ticker);
      rng.disabled = false;
      check();
    });
  };
  const form = el("form", { className: "number" }, number, el("div", { className: "line" }, rng, lock));
  form.onsubmit = (e) => { e.preventDefault(); if (!lock.disabled) choose(Number(number.value)); };
  focusOn(form);
  number.focus();
}

function drawing(strokes, animate) {
  const ns = "http://www.w3.org/2000/svg";
  const paper = document.createElementNS(ns, "svg");
  paper.setAttribute("viewBox", "0 0 200 200");
  paper.setAttribute("class", animate ? "paper live" : "paper");
  strokes.forEach((s, i) => {
    const path = document.createElementNS(ns, "path");
    path.setAttribute("d", s.path);
    path.setAttribute("stroke", s.color);
    path.setAttribute("stroke-width", s.width);
    path.setAttribute("pathLength", 1);
    path.style.animationDelay = `${i * 1.6}s`;
    paper.append(path);
  });
  return paper;
}

const marks = { X: "✕", O: "◯", ".": "" };

function grid3(cells) {
  return el("div", { className: "grid3" }, ...cells);
}

function ownMatch() {
  const cells = Array.from({ length: 9 }, (_, i) => {
    const cell = el("button", { type: "button", ariaLabel: `Square ${i + 1}` });
    cell.onclick = () => { send({ type: "choose", phase: state.phase, value: i }); sound.lock(); };
    return cell;
  });
  const me = el("p");
  const rival = el("p");
  const status = rule("");
  focusOn(el("div", { className: "duel" }, me, grid3(cells), rival), status);
  return () => {
    const m = state.you?.match;
    if (!m) return;
    const faces = [m.x, m.o];
    const face = (node, seat, label) => {
      node.replaceChildren(el("b", { textContent: faces[seat].emoji }), el("span", { textContent: label }), el("i", { className: "XO"[seat], textContent: marks["XO"[seat]] }));
      node.classList.toggle("active", !m.over && m.next === seat);
    };
    face(me, m.seat, "You");
    face(rival, 1 - m.seat, faces[1 - m.seat].name);
    cells.forEach((cell, i) => {
      cell.textContent = marks[m.board[i]];
      cell.className = m.board[i];
      cell.disabled = !m.yours || m.board[i] !== ".";
    });
    status.textContent = m.over ? (m.winner < 0 ? "A draw. You both stay!" : m.winner === m.seat ? "You won!" : "You lost…") : m.yours ? "Your turn" : `${faces[1 - m.seat].name} is thinking…`;
  };
}

// Spectators, and the stream, watch several matches at once.
function allMatches() {
  const wall = el("div", { className: "wall" });
  focusOn(wall);
  return () => wall.replaceChildren(...state.data.boards.map((m) => {
    const side = (seat) => el("b", { className: m.over ? (m.winner === 1 - seat ? "beaten" : "") : m.next === seat ? "active" : "", textContent: [m.x, m.o][seat].emoji, title: [m.x, m.o][seat].name });
    return el("div", {}, side(0), grid3([...m.board].map((c) => el("span", { className: c, textContent: marks[c] }))), side(1));
  }));
}

function coinFace(side) {
  const face = el("span", { className: `coin-face ${side}` });
  if (side === "heads") {
    const head = document.querySelector("#neuro svg").cloneNode(true);
    face.append(head);
  } else {
    face.textContent = "🐢";
  }
  return face;
}

function options(d) {
  return el("div", { className: "options" }, ...d.options.map((text, i) => {
    const letter = "ABCD"[i];
    const button = el("button", { type: "button", disabled: !!d.answer }, el("b", { textContent: letter }), el("span", { textContent: text }));
    button.style.setProperty("--c", palette[i]);
    button.classList.toggle("wrong", !!d.answer && d.answer !== letter);
    button.classList.toggle("mine", !!d.answer && state.you?.choice === letter);
    button.onclick = () => choose(letter);
    return button;
  }));
}

const reveals = {
  cookie(d) {
    const orders = el("div", { className: "orders" }, el("figure", { className: "slam" }, cookie(d.cookie), el("figcaption", { textContent: "Her order" })));
    if (state.you?.alive && state.you.choice) orders.append(el("figure", {}, cookie(state.you.choice), el("figcaption", { textContent: "Yours" })));
    focusOn(orders, rule(`${d.cookie.dough} dough, ${d.cookie.coloring} ${d.cookie.icing}, ${d.cookie.decorations} on top`));
    sound.reveal();
  },
  mind(d) {
    focusOn(options(d));
    sound.reveal();
  },
  number(d) {
    const digits = el("p", { className: "digits", textContent: "?" });
    const mine = state.you?.alive && state.you.choice ? rule(`You said ${state.you.choice}`) : "";
    focusOn(digits, mine);
    let spins = 0;
    landed = false;
    every(70, () => {
      if (++spins <= 22) {
        digits.textContent = 1 + Math.floor(Math.random() * 100);
        return sound.tick();
      }
      digits.textContent = d.number;
      digits.classList.add("slam");
      land();
    });
  },
  draw(d) {
    focusOn(drawing(d.strokes, false));
    sound.reveal();
  },
  // On the grid: the spotlight slows down and stops on the victim.
  kick(d) {
    landed = false;
    let step = 0;
    every(130, () => {
      step++;
      if (step >= 24) {
        spotlight(d.id);
        land();
      } else if (step < 12 || step % 3 === 0) roam();
    });
  },
  coin(d) {
    landed = false;
    focusOn(el("div", { className: `coin to-${d.side}` }, coinFace("heads"), coinFace("tails")));
    let ticks = 0;
    every(200, () => (++ticks < 11 ? sound.tick() : land()));
  },
  vote(d) {
    focusOn(el("p", { className: "defendant", textContent: d.emoji }), rule(`${d.stay} said stay, ${d.out} said out`), big(d.verdict === "stay" ? "Stays!" : "Out!"));
    sound.reveal();
  },
};

const scenes = {
  intro() {
    focusOn(big(games[state.game].title), rule(games[state.game].rule));
    sound.title();
  },
  play(d) { return plays[state.game](d); },
  wait() { if (state.game === "kick") every(180, roam); },
  reveal(d) { reveals[state.game](d); },
  // Neuro does the talking, from her own corner.
  roast(d) {
    focusOn(el("figure", { className: "accused slam" }, cookie(d.cookie), el("figcaption", { textContent: `${d.emoji} ${d.name}` })));
    sound.reveal();
  },
  winner(d) {
    focusOn(el("p", { className: "crown slam", textContent: d.emoji }), big(d.name));
    for (let i = 0; i < 50; i++) {
      const bit = el("i", { className: "confetti" });
      bit.style.cssText = `left:${Math.random() * 100}%;background:${palette[i % palette.length]};animation-duration:${2.5 + Math.random() * 3}s;animation-delay:${-Math.random() * 5}s`;
      $("focus").append(bit);
    }
    sound.win();
  },
};

// ---- rendering ----

// headline returns the title and the line below it.
function headline() {
  const { phase, game, data: d, you } = state;
  const name = state.neuro.name;
  const dice = d && d.byNeuro === false ? ` ${name} didn't answer, so the dice chose.` : "";
  switch (phase) {
    case "lobby":
      return ["NeuroBox", you ? (state.host ? "You're in. Start the show when everyone is here." : "You're in. The show starts soon.") : "Guess what Neuro will choose, or get buzzed out. Join on the side, or just watch."];
    case "play": {
      const [title, up, watch] = {
        cookie: () => ["Which cookie will she order?", "Choose what each machine drops."],
        mind: () => [d.question, "What would she say?"],
        number: () => ["Which number will she pick?", "Type a number from 1 to 100, or let RNG decide."],
        draw: () => ["What did she draw?", "Guess as often as you like.", "Everyone is guessing."],
        tictactoe: () => ["Tic tac toe", "Three in a row wins.", `${d.left} ${d.left === 1 ? "match" : "matches"} still going.` + (d.odd ? ` ${d.odd.emoji} ${d.odd.name} has no opponent.` : "")],
        coin: () => ["Heads or tails?", "Too many are out. Call it right and you're back in!", `Too many are out, so ${d.players} of them flip a coin to come back.`],
        vote: () => [`Should ${d.emoji} ${d.name} stay?`, "They had no opponent. You lost, so you decide.", "They had no opponent, so the losers decide."],
      }[game]();
      if (!you?.turn) return [title, watch || "Who still has to pick?"];
      if (you.choice === null) return [title, up];
      return [title, game === "draw" ? "You got it! Waiting for the others…" : game === "tictactoe" ? "Waiting for the other matches…" : "Locked in. Waiting for the others…"];
    }
    case "writing": return game === "draw" ? ["She is choosing what to draw…", "Get ready to guess."] : ["She is writing a question…", "It's about her. Get ready."];
    case "wait":
      return {
        cookie: ["She is reading the menu…", "Answers are locked."],
        kick: ["Hmm, who should I kick?", "She only sees the numbers."],
        coin: ["She is flipping the coin…", "Calls are locked."],
        vote: ["It's a tie!", `${name} has the last word.`],
      }[game] || ["She is picking a number…", "Answers are locked."];
    case "reveal":
      switch (game) {
        case "cookie": return ["Her order is in", "You need at least 2 of 4 right to stay." + dice];
        case "mind": return [d.question, `The answer is ${d.answer}.` + dice];
        case "draw": return [`It's a ${d.answer}!`, `${d.solved} got it.` + dice];
        case "kick": return landed ? [`Number ${d.number}: ${d.emoji} ${d.name}`, (you?.id === d.id ? "That's you…" : "") + dice] : ["Hmm, who should I kick?", ""];
        case "coin": return landed ? [`It's ${d.side}!`, (you?.turn && you.choice ? (you.choice === d.side ? "You called it!" : "Not your side…") : "") + dice] : ["The coin is in the air…", ""];
        case "vote": return [`${d.emoji} ${d.name} ${d.verdict === "stay" ? "stays" : "is out"}`, d.tied ? (d.byNeuro ? `It was a tie, so ${name} decided.` : `It was a tie.${dice}`) : "The losers have spoken."];
      }
      return ["Her number is…", dice];
    case "buzz": {
      if (d.allFailed) return ["Everybody failed!", "So everybody stays."];
      const out = d.out || [];
      return [out.length ? `${out.length} buzzed out` : "Nobody is out!", !you ? "" : out.includes(you.id) ? "That includes you. Stick around and watch!" : you.alive ? "You're still in!" : ""];
    }
    case "back": {
      const n = (d.saved || []).length;
      return [n ? `${n} back in the show` : "Nobody called it", you && d.saved?.includes(you.id) ? "The coin saved you!" : ""];
    }
    case "roast_wait": return ["She has something to say…", "Somebody's cookie caught her eye."];
    case "roast": return [`${name} has thoughts`, ""];
    case "winner": return ["Last one standing", "The next show can start in a moment."];
  }
  if (finalFew()) return [`Only ${state.alive} left!`, "Last one standing wins."];
  return ["", ""]; // the title card speaks for itself
}

// The end of a show gets red lights and a heartbeat.
function finalFew() {
  return state.phase !== "lobby" && state.phase !== "winner" && state.tiles.length <= 3;
}

// The grid is hidden while you play and comes back once you have picked.
function zoomedOut() {
  const { phase, game, you } = state;
  if (game === "kick") return phase !== "intro" && phase !== "winner";
  if (phase === "play") return you?.turn ? you.choice !== null : !["draw", "tictactoe"].includes(game);
  return !["intro", "reveal", "roast", "winner"].includes(phase);
}

let shownKey = "";
let refreshScene;

function render() {
  const { you, phase, game } = state;
  // Your turn is part of the key, so a reconnect mid-game redraws the scene.
  const key = [phase, game, you?.id, phase === "play" && you?.turn].join("/");
  const newPhase = key !== shownKey;
  if (newPhase) {
    shownKey = key;
    landed = true;
    clearInterval(ticker);
  }
  $("arena").classList.toggle("zoomed-out", zoomedOut());
  updateBoard(newPhase);
  if (newPhase) refreshScene = scenes[phase]?.(state.data);
  refreshScene?.();
  document.body.classList.toggle("final", finalFew());
  document.body.classList.toggle("host", state.host);
  document.body.classList.toggle("roasting", phase === "roast");

  const lobby = phase === "lobby";
  $("left").firstElementChild.textContent = lobby ? state.tiles.length : state.alive;
  $("left").lastElementChild.textContent = lobby ? "in the room" : "still in";
  $("join").hidden = !!you;
  $("you").hidden = !you;
  if (you) $("you").textContent = `${you.emoji} ${you.name}${lobby || you.alive ? "" : you.turn ? " (one more chance)" : " (watching)"}`;
  $("host").hidden = !state.host;
  $("start").hidden = !lobby;
  $("skip").hidden = lobby;
  renderText();
  tick();
}

function renderText() {
  const { neuro, phase, game } = state;
  const [title, subtitle] = headline();
  $("title").textContent = title;
  $("subtitle").textContent = subtitle;

  $("neuro").className = `${neuro.connected ? "connected" : ""} ${neuro.thinking ? "thinking" : ""}`;
  $("neuro-name").textContent = neuro.connected ? neuro.name : `${neuro.name} is not connected`;
  let line = neuro.says;
  if (phase === "roast") line = state.data.text;
  else if (neuro.thinking || !landed) line = game === "kick" ? "Hmm, who should I kick?" : neuro.thinking ? "Hmm…" : "";
  $("bubble").textContent = line;
  $("bubble").hidden = !line;
}

let lastSecond = 0;
function tick() {
  const left = Math.max(0, Math.ceil((endsAt - Date.now()) / 1000));
  const running = !!endsAt && !!state && state.accepting && !(state.game === "tictactoe" && !state.you?.match?.yours);
  $("timer").hidden = !running;
  $("timer").textContent = left;
  $("timer").classList.toggle("low", left <= 5);
  if (running && left !== lastSecond && left > 0) {
    if (finalFew()) sound.heart();
    else if (left <= 5) sound.tick();
  }
  lastSecond = left;
}
setInterval(tick, 200);

$("join").onsubmit = (e) => {
  e.preventDefault();
  const name = $("name").value.trim();
  sessionStorage.setItem("name", name);
  send({ type: "join", name, token });
};
$("start").onclick = () => send({ type: "start" });
$("skip").onclick = () => send({ type: "skip" });

connect();
