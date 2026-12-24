"use strict";

// The cookie minigame: how a cookie looks, and the bakery it is made in.
// Loaded before app.js, whose helpers (el, svg, focusOn, choose, sound) it
// uses once the game runs.

const doughs = { vanilla: "#e9c48b", chocolate: "#7a4a2f", gingerbread: "#c07a3e" };
const colors = { pink: "#f48fb8", teal: "#52c5bd", purple: "#a583dd" };
const cream = "#fff6ea";
const spots = [[50, 27], [71, 38], [73, 62], [52, 74], [29, 63], [30, 38], [50, 50]];

// One piece of each decoration, drawn around 0,0.
const toppings = {
  sprinkles: (i) => `<rect x="-5" y="-2" width="10" height="4" rx="2" fill="${["#fff", "#ffd54a", "#3a2036"][i % 3]}" transform="rotate(${i * 50})"/>`,
  hearts: () => `<path d="M0 6C-9-1-5-7 0-3 5-7 9-1 0 6Z" fill="#d42c4c" stroke="#fff"/>`,
  stars: () => `<path d="M0-7 2-2 7-2 3 1 4 6 0 3-4 6-3 1-7-2-2-2Z" fill="#ffd54a" stroke="#8a6410" stroke-width=".7"/>`,
};

function icingArt(icing, color) {
  if (icing === "glaze") return `<circle cx="50" cy="50" r="35" fill="${color}"/><path d="M27 37a28 28 0 0 1 17-13" stroke="#fff" stroke-width="4" stroke-linecap="round" fill="none" opacity=".7"/>`;
  if (icing === "drizzle") return `<path d="M16 38 30 22 28 66 46 14 44 86 60 14 58 86 74 22 72 74 85 42" stroke="${color}" stroke-width="6" stroke-linejoin="round" stroke-linecap="round" fill="none"/>`;
  if (icing !== "buttercream") return "";
  const dollops = Array.from({ length: 12 }, (_, i) => {
    const a = (i / 12) * 2 * Math.PI;
    return `<circle cx="${50 + 28 * Math.cos(a)}" cy="${50 + 28 * Math.sin(a)}" r="9" fill="${color}" stroke="rgb(0 0 0 / 12%)"/>`;
  });
  return `${dollops.join("")}<circle cx="50" cy="50" r="28" fill="${color}"/>`;
}

// The top of a cookie on a 100 by 100 canvas, in layers that can move on their
// own. Lying on the belt it is squashed, so its toppings get stretched back.
function cookieArt(c, lying = false) {
  const icing = icingArt(c.icing, colors[c.coloring] || cream);
  const topping = toppings[c.decorations];
  const dough = doughs[c.dough];
  const crumbs = [[22, 24], [80, 27], [86, 60], [16, 68], [62, 90]].map(([x, y]) => `<circle cx="${x}" cy="${y}" r="2.2" fill="rgb(0 0 0 / 18%)"/>`).join("");
  return `<g class="l-dough">${lying ? `<path d="M5 50v20a45 45 0 0 0 90 0V50Z" fill="${dough}"/><path d="M5 50v20a45 45 0 0 0 90 0V50Z" fill="rgb(0 0 0 / 28%)"/>` : ""}
      <circle cx="50" cy="50" r="45" fill="${dough}"/>${crumbs}</g>
    <g class="l-icing">${lying ? `<g transform="translate(0 7)" style="filter: brightness(.78)">${icing}</g>` : ""}${icing}</g>
    <g class="l-top">${topping ? spots.map(([x, y], i) => `<g transform="translate(${x} ${y})${lying ? " scale(1 1.6)" : ""}">${topping(i)}</g>`).join("") : ""}</g>`;
}

function cookie(c) {
  return svg(`<svg class="cookie" viewBox="0 0 100 100" aria-hidden="true"><circle cx="50" cy="52" r="45" fill="rgb(0 0 0 / 15%)"/>${cookieArt(c)}</svg>`);
}

// ---- the bakery ----

const sceneWidth = 1180;
const sceneHeight = 680;
const stops = [150, 380, 610, 840, 1070]; // under each machine, then the box
const line = `stroke="#2a1238" stroke-width="5" stroke-linejoin="round" stroke-linecap="round"`;

// Each machine hangs from the ceiling at x 0 and lets go at y 240.
const machineArt = {
  // A mixer with a whisk going round in the batter.
  dough: `
    <path d="M-88 96H88C86 168 44 200 0 200S-86 168-88 96Z" fill="#cfc4e6" ${line}/>
    <path d="M-66 112C-62 152-42 176-18 184" stroke="#fff" stroke-width="9" stroke-linecap="round" fill="none" opacity=".75"/>
    <ellipse cy="96" rx="88" ry="19" fill="#8f7cb0" ${line}/><ellipse cy="99" rx="74" ry="13" fill="#e9c48b"/><path d="M-46 99C-20 90 20 108 48 98" stroke="#c99e5f" stroke-width="5" stroke-linecap="round" fill="none"/>
    <path d="M0 30V58" ${line}/><g class="whisk" fill="none" stroke="#f4effa" stroke-width="5"><path d="M0 54C-34 66-28 100 0 102 28 100 34 66 0 54ZM0 54C-13 68-11 98 0 102 11 98 13 68 0 54Z"/></g>
    <rect x="-34" y="14" width="68" height="34" rx="14" fill="#ff7eb0" ${line}/>
    <circle cx="-52" cy="140" r="6" fill="#ff7eb0"/><circle cy="152" r="6" fill="#ff7eb0"/><circle cx="52" cy="140" r="6" fill="#ff7eb0"/>
    <path d="M-28 196H28L18 238H-18Z" fill="#1cb5a8" ${line}/>`,
  // Three piping bags, the middle one in front.
  icing: `
    ${[-58, 58].map((x) => `<g transform="translate(${x} 0)"><path d="M-36 58H36L9 168H-9Z" fill="${x < 0 ? "#ffe0a6" : "#d9f3ee"}" ${line}/><path d="M-9 168H9L5 186H-5Z" fill="#ffc83d" ${line}/><rect x="-40" y="44" width="80" height="20" rx="10" fill="#a583dd" ${line}/></g>`).join("")}
    <clipPath id="bag"><path d="M-62 60H62L15 212H-15Z"/></clipPath>
    <path d="M-62 60H62L15 212H-15Z" fill="#fffaf3"/>
    <g clip-path="url(#bag)" stroke="#ff7eb0" stroke-width="17"><path d="M-80 104 80 50M-80 150 80 96M-80 196 80 142M-80 242 80 188"/></g>
    <path d="M-62 60H62L15 212H-15Z" fill="none" ${line}/>
    <path d="M-15 212H15L10 226 14 240H-14L-10 226Z" fill="#ffc83d" ${line}/>
    <rect x="-70" y="38" width="140" height="28" rx="14" fill="#7b3fc4" ${line}/>`,
  // Three flasks of food coloring that meet in a shower head.
  coloring: `
    <path d="M-60 140C-60 190-14 172-10 204M60 140C60 190 14 172 10 204M0 150V204" stroke="#2a1238" stroke-width="20" fill="none"/>
    <path d="M-60 140C-60 190-14 172-10 204" stroke="#f48fb8" stroke-width="10" fill="none"/><path d="M60 140C60 190 14 172 10 204" stroke="#a583dd" stroke-width="10" fill="none"/><path d="M0 150V204" stroke="#52c5bd" stroke-width="10" fill="none"/>
    ${[[-62, "#f48fb8"], [62, "#a583dd"], [0, "#52c5bd"]].map(([x, c]) => `<g transform="translate(${x} ${x ? 104 : 114})">
      <rect x="-13" y="-68" width="26" height="42" fill="#efe9f8" ${line}/><circle r="40" fill="#f6f1ff" ${line}/>
      <path d="M-35-4C-18-14 16 6 35-4A35 35 0 0 1-35-4Z" fill="${c}"/>
      <g fill="#fff"><circle class="bubble" cx="-12" cy="14" r="5"/><circle class="bubble" cx="8" cy="8" r="4"/><circle class="bubble" cx="14" cy="20" r="3"/></g>
      <path d="M-24-16A29 29 0 0 1-8-28" stroke="#fff" stroke-width="7" stroke-linecap="round" fill="none"/></g>`).join("")}
    <rect x="-86" y="22" width="172" height="24" rx="12" fill="#ffc83d" ${line}/>
    <path d="M-20 202H20L38 238H-38Z" fill="#cfc4e6" ${line}/>`,
  // A gumball machine full of decorations, with a crank.
  decorations: `
    <g class="crank"><path d="M52 192H94V174" fill="none" stroke="#2a1238" stroke-width="13" stroke-linecap="round" stroke-linejoin="round"/><circle cx="94" cy="168" r="11" fill="#ff5468" ${line}/></g>
    <circle cy="106" r="72" fill="#f6f1ff" ${line}/>
    ${[[-44, 126], [-20, 142], [6, 150], [32, 140], [48, 118], [-30, 108], [-4, 122], [22, 112], [-52, 100], [2, 98], [44, 94], [-22, 86], [24, 84]].map(([x, y], i) => `<g transform="translate(${x} ${y}) rotate(${i * 47}) scale(1.9)">${Object.values(toppings)[i % 3](i % 3 ? i : i + 1)}</g>`).join("")}
    <path d="M-48 80A54 54 0 0 1-18 54" stroke="#fff" stroke-width="10" stroke-linecap="round" fill="none"/>
    <rect x="-40" y="22" width="80" height="22" rx="11" fill="#1cb5a8" ${line}/>
    <path d="M-52 168H52L42 208H-42Z" fill="#ff7eb0" ${line}/><path d="M0 199C-16 187-9 176 0 183 9 176 16 187 0 199Z" fill="#fff"/>
    <path d="M-22 208H22V238H-22Z" fill="#cfc4e6" ${line}/>`,
};

const cable = `<path d="M-9-40V44H9V-40Z" fill="#fff" ${line}/><path d="M-7 4 7-8M-7 26 7 14" stroke="#ff7eb0" stroke-width="7"/>`;

function sceneSVG(parts) {
  const every = (from, to, step, draw) => Array.from({ length: Math.ceil((to - from) / step) }, (_, i) => draw(from + i * step)).join("");
  return `<svg viewBox="0 0 ${sceneWidth} ${sceneHeight}" aria-hidden="true">
    <defs>
      <linearGradient id="wall" x2="0" y2="1"><stop stop-color="#ff9ec1"/><stop offset="1" stop-color="#ffd9e3"/></linearGradient>
      <linearGradient id="steel" x2="0" y2="1"><stop stop-color="#fbf8ff"/><stop offset="1" stop-color="#c4b6dc"/></linearGradient>
      <pattern id="floor" width="80" height="40" patternUnits="userSpaceOnUse" y="650"><path d="M0 0H80V40H0Z" fill="#fffaf3"/><path d="M0 0H40V40H0Z" fill="#7b3fc4"/></pattern>
    </defs>
    <rect x="-600" width="2400" height="${sceneHeight}" fill="url(#wall)"/>
    <g stroke="#ffc2d6" stroke-width="3">${every(-600, 1800, 80, (x) => `<path d="M${x} 0V380"/>`)}</g>
    <path d="M495 356C330 236 402 122 495 200 588 122 660 236 495 356Z" fill="#ff8db6" opacity=".45"/>
    <rect x="-600" width="2400" height="16" fill="#7b3fc4"/>

    <g transform="translate(1070 0)">
      <path d="M-40-10V44M40-10V44" ${line}/><rect x="-86" y="40" width="172" height="140" rx="22" fill="#e8327c" ${line}/><rect x="-70" y="56" width="140" height="108" rx="12" fill="#1d0c28"/>
      <g fill="#8ff0e6"><rect class="blink" x="-34" y="78" width="13" height="26" rx="6.5"/><rect class="blink" x="21" y="78" width="13" height="26" rx="6.5"/></g>
      <text y="150" text-anchor="middle" fill="#ffc83d" font-size="26" font-weight="900" font-family="Trebuchet MS, sans-serif">Order: ???</text>
    </g>

    <path d="M-600 366H1010L980 426H-600Z" fill="#463653" ${line}/>
    <clipPath id="belt"><path d="M-600 368H1006L978 424H-600Z"/></clipPath>
    <g clip-path="url(#belt)"><g class="treads" stroke="#6b5480" stroke-width="4">${every(-900, 1100, 57.5, (x) => `<path d="M${x + 28} 366 ${x} 426"/>`)}</g></g>
    <path d="M985 366H1155L1170 350H1000Z" fill="#c42465" ${line}/><path d="M985 366H1155V430H985Z" fill="#a51d55"/>
    <g class="cart"></g>
    <path d="M980 398H1160V458H980Z" fill="#ff7eb0" ${line}/><path d="M1070 448C1042 428 1054 408 1070 420 1086 408 1098 428 1070 448Z" fill="#fff"/>

    <rect x="-600" y="426" width="1580" height="34" fill="#7b3fc4" ${line}/>
    ${[-80, 35, 265, 495, 725, 955].map((x) => `<g class="roller"><circle cx="${x}" cy="443" r="12" fill="#cfc4e6" ${line}/><path d="M${x - 8} 443H${x + 8}" stroke="#2a1238" stroke-width="4"/></g>`).join("")}
    ${parts.map((p, i) => `<text class="sign" x="${stops[i]}" y="451">${p.name}</text>`).join("")}
    <rect x="-600" y="460" width="2400" height="192" fill="url(#steel)" ${line}/>
    ${[35, 265, 495, 725, 955].map((x) => `<path d="M${x} 462V650" stroke="#9c89b8" stroke-width="4"/>`).join("")}
    <rect x="-600" y="652" width="2400" height="60" fill="url(#floor)"/>

    <g class="pour"></g>
    ${parts.map((p, i) => `<g transform="translate(${stops[i]} 0)"><g class="machine"><g class="body">${cable}${machineArt[p.name] || ""}</g><circle class="lamp" cy="24" r="9" ${line}/></g></g>`).join("")}
  </svg>`;
}

// What falls out of a machine, starting at its nozzle.
function pouring(name, option) {
  const many = (n, draw) => Array.from({ length: n }, (_, i) => draw(i, Math.round(Math.random() * 90 - 45), (i * 0.04).toFixed(2))).join("");
  switch (name) {
    case "dough": return `<g class="drop"><path d="M0 214C-30 226-38 268 0 272 38 268 30 226 0 214Z" fill="${doughs[option]}" ${line}/></g>`;
    case "icing": return `<rect class="stream" x="-10" y="236" width="20" height="148" rx="10" fill="${cream}" stroke="#e5d3bd" stroke-width="3"/>`;
    case "coloring": return many(14, (i, x, d) => `<g class="drop" style="--d:${d / 2}s"><path transform="translate(${x * 0.8} 240)" d="M0-13C9 0 9 9 0 9S-9 0 0-13Z" fill="${colors[option]}"/></g>`);
    case "decorations": return many(12, (i, x, d) => `<g class="drop" style="--d:${d / 2}s"><g transform="translate(${x * 0.35} 240) rotate(${i * 40}) scale(1.7)">${toppings[option](i)}</g></g>`);
  }
  return "";
}

function optionIcon(name, option) {
  if (name === "dough" || name === "icing") return cookie({ dough: "vanilla", [name]: option, coloring: name === "icing" ? "pink" : "" });
  const art = name === "coloring" ? `<path d="M50 6C86 50 84 94 50 94S14 50 50 6Z" fill="${colors[option]}" ${line}/><path d="M34 62C34 74 40 80 48 82" stroke="#fff" stroke-width="7" stroke-linecap="round" fill="none"/>`
    : option === "sprinkles" ? [[26, 30], [66, 24], [46, 52], [78, 60], [24, 74], [58, 82]].map(([x, y], i) => `<g transform="translate(${x} ${y}) scale(3)">${toppings.sprinkles(i % 3 ? i : i + 1)}</g>`).join("")
    : `<g transform="translate(50 52) scale(6)">${toppings[option](0)}</g>`;
  return svg(`<svg viewBox="0 0 100 100" aria-hidden="true">${art}</svg>`);
}

// A cookie rides the belt from left to right. Under each machine you choose
// what falls onto it, and at the end it lands in the box.
function bakery(d) {
  let picked = {};
  let at = 0;
  let busy = false;

  const drawing = svg(sceneSVG(d.parts));
  const [cart, pour] = [drawing.querySelector(".cart"), drawing.querySelector(".pour")];
  const machines = drawing.querySelectorAll(".machine");
  const units = (n) => `calc(var(--u) * ${n})`;

  const panels = d.parts.map((part, i) => {
    const panel = el("div", { className: "panel" }, ...part.options.map((option) => {
      const button = el("button", { type: "button", className: "option", value: option }, optionIcon(part.name, option), option);
      button.onclick = () => drop(part.name, option);
      return button;
    }));
    panel.setAttribute("role", "group");
    panel.setAttribute("aria-label", part.name);
    panel.style.left = units(stops[i] - 102);
    return panel;
  });
  const serve = el("button", { type: "button", className: "serve", textContent: "Serve it" });
  const again = el("button", { type: "button", textContent: "Start over" });
  const last = el("div", { className: "panel" }, serve, again);
  last.style.left = units(stops[4] - 102);
  serve.onclick = () => choose(picked);
  again.onclick = () => {
    [picked, at] = [{}, 0];
    ride(true);
  };

  const scene = el("div", { className: "scene" }, drawing, ...panels, last);
  const kitchen = el("div", { className: "kitchen" }, scene);

  // The whole bakery fits on a wide screen. A phone follows the cookie.
  function aim() {
    const unit = kitchen.clientHeight / sceneHeight;
    if (!unit) return;
    const extra = kitchen.clientWidth - sceneWidth * unit;
    const x = extra >= 0 ? extra / 2 : Math.min(0, Math.max(extra, kitchen.clientWidth / 2 - stops[at] * unit));
    kitchen.style.setProperty("--u", `${unit}px`);
    scene.style.transform = `translateX(${x}px)`;
  }
  new ResizeObserver(aim).observe(kitchen);

  function refresh() {
    machines.forEach((node, i) => node.classList.toggle("on", i === at && !busy));
    panels.forEach((panel, i) => {
      panel.classList.toggle("on", i === at && !busy);
      for (const button of panel.children) {
        button.disabled = i !== at || busy;
        button.classList.toggle("used", picked[d.parts[i].name] === button.value);
      }
    });
    serve.disabled = busy || at < d.parts.length;
    again.disabled = busy || at === 0;
    last.classList.toggle("on", !serve.disabled);
  }

  function ice(fresh) {
    cart.dataset.fresh = fresh;
    cart.innerHTML = `<path class="paper-sheet" d="M-94 370H114L86 422H-122Z" fill="#fffdf6" stroke="#d9cfe6" stroke-width="3" stroke-linejoin="round"/>
      ${picked.dough ? `<ellipse class="paper-sheet" cy="405" rx="92" ry="16" fill="rgb(0 0 0 / 22%)"/><g transform="translate(-92 308) scale(1.84 .94)">${cookieArt(picked, true)}</g>` : ""}`;
  }

  // Moves the cookie, or a fresh sheet of paper, to the current stop.
  function ride(fresh) {
    if (fresh) {
      ice("");
      cart.classList.add("new");
      cart.style.transform = "translateX(-160px)";
      cart.getBoundingClientRect(); // start there, without a transition
      cart.classList.remove("new");
    }
    const boxed = at === d.parts.length;
    cart.classList.toggle("boxed", boxed);
    cart.style.transform = `translate(${stops[at]}px, ${boxed ? -12 : 0}px)`;
    busy = true;
    kitchen.classList.add("moving");
    refresh();
    aim();
    setTimeout(() => {
      busy = false;
      kitchen.classList.remove("moving");
      refresh();
    }, 800);
  }

  function drop(name, option) {
    busy = true;
    refresh();
    const machine = machines[at];
    machine.classList.add("pouring");
    pour.setAttribute("transform", `translate(${stops[at]} 0)`);
    pour.innerHTML = pouring(name, option);
    setTimeout(() => {
      picked = { ...picked, [name]: option };
      ice(name);
      sound.clunk();
    }, 430);
    setTimeout(() => {
      machine.classList.remove("pouring");
      pour.innerHTML = "";
      at++;
      ride();
    }, 1000);
  }

  $("focus").replaceChildren(kitchen);
  aim();
  ride(true);
}
