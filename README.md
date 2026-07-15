# 🐍 Snake — Mongoose Egg Hunt

A polished take on the classic Snake game, written in **Go** with the
[Ebitengine](https://ebitengine.org) 2D game engine.

You steer the snake's head around the board and eat **every mongoose egg**
to advance to the next board. Each board adds obstacles and gets faster.
Run into your own tail, a wall, or an obstacle and you die.

### Twists 🥚
**Every egg looks identical** — you never know what you're biting into. Hidden
among the plain eggs on each board:

- **Rotten egg** — eat it and you crawl in slow motion for a few seconds. From
  **board 6 onward, multiple eggs go rotten.**
- **Frenzy egg** — flash rainbow and **phase through** your own tail *and*
  obstacle walls, and **wrap around** the arena edges, for a few seconds (+25
  points). The mongoose can still get you, though.
- **Stretch egg** — you grow much **longer** for a brief, dangerous while, then
  shrink back (+15 points).
- **Poison egg** — turn **red**: the **mongoose can't catch you** (it flees on
  contact) for a few seconds. Walls, edges, and your own tail are still deadly
  (+20 points).

The HUD's `EGGS` counter only counts the *good* eggs, so if you can see more
eggs on the board than the counter shows, you know surprises are out there —
just not which ones.

### Growing boards 🗺️ (one new thing per board)
- **Boards 1–2:** small and open — just eat eggs.
- **Board 3:** the arena grows and **walls** appear.
- **Board 4:** the **mongoose** arrives — and so does the **weapon egg**, so you
  can fight back.
- **Board 5:** **egg waves** begin; the board keeps growing to full size by board 6.

### The mongoose 🦡
From **board 4 onward**, a roaming amber mongoose hunts your head. It now
**pathfinds around walls** and gets **smarter and faster every board** (less
random wandering, quicker steps). Touch it and you die — unless you're
poison-red (it recoils and flees) or you **stun** it with the spread shot.

### Weapons (Space) 🔫
From board 4 you can pick up a hidden **weapon egg**. Weapons live in a single
slot and **don't stack** — eating a new one replaces whatever you held (Contra
style), so **Space** always activates "your current weapon":

- **Spread shot** — your head glows; *hold* **Space** to fire a 3-way Contra
  spread. A hit **stuns** the mongoose (dazed and pale for a few seconds — never
  hurt, just stalled).
- **Air support** ✈️ — *tap* **Space** to call an **airstrike**: a jet roars
  across and carpet-bombs the path you were on **~3 seconds ago**, plus a strip
  to either side. It **blasts away walls** and **stuns the mongoose** caught in
  it. Since the mongoose chases your trail, "3 seconds ago" is right where it's
  hunting — so the strike tends to drop bombs on your pursuer. Your own snake and
  eggs are immune (it's *your* air support). The blast **length grows** and the
  **call-in window shrinks** as you climb.

### Title screen 📺
Old-school **attract mode** instead of a wall of instructions — you learn by
playing. The title screen plays a looping, auto-played **demo** (~15s, with the
top-3 scores under the title), then flips to a full **high-scores page** (~9s),
then back to the demo, around and around.

### Effect durations
Effects escalate like a classic arcade game:
- **Helpful** power-ups (frenzy ~8s, poison ~7s, weapon ~12s on debut) start long
  and **shrink** with each board, down to a floor — the same boost becomes a
  briefer, more precious window deep in a run.
- **Stretch is a detriment**, so it does the opposite: it **grows** with the
  level (~4s → ~8s) — a worse trap the deeper you go.
- The rotten-egg slowdown stays a **constant** short length so it never overstays.

(The weapon only appears from board 4, alongside the mongoose, so its timer is
tuned to start at ~12s right when it debuts.)

### Cheat (for testing) 🎛️
Press a **number key 1–9** during play to jump straight to that board.

**Don't dawdle** (from board 3 on). A `WAVE` timer counts down; when it hits
zero, a couple of fresh eggs appear — gently — and it backs off once the board
is already busy. Boards 1–2 have no waves at all: a calm warm-up.

### High scores 🏆
Land a **top-8 score** and you'll enter your **initials**, arcade-style. The
leaderboard shows each entry's initials, score, and the board it reached. It's
all stored in a real **SQLite database** (pure-Go driver, no C toolchain) in the
game folder itself:

```
./scores.db
```

The leaderboard appears on the title and game-over screens. To wipe it,
**hold `DEL` (or Backspace) for ~2 seconds** on either of those screens — a
progress bar fills as you hold, and releasing early cancels.

## Controls
| Key | Action |
| --- | --- |
| Arrow keys / WASD | Steer the head |
| Space / Enter | Start · advance to next board |
| R | Restart after dying |
| F / F11 | Toggle fullscreen |
| Esc | Leave fullscreen, then quit |
| Q | Quit immediately |

## Getting started (run it locally)

Cloned the repo and want to play? Here's everything you need.

> **Never written Go before? You don't need to.** 🙂 You won't write or even read
> any Go to play this — "Go" here is just the free toolchain that turns the source
> code into a running game. The commands below are all copy‑paste; there's no
> project to configure, no `GOPATH`, no IDE required. If you can open a terminal
> and paste a few lines, you're set.

### 1. Install Go

Go is a free download from Google. Pick your platform:

- **macOS** — easiest is the official installer (the `.pkg`) from
  [go.dev/dl](https://go.dev/dl/). Double‑click it and follow the prompts. (Or, if
  you use [Homebrew](https://brew.sh): `brew install go`.)
- **Windows** — download the `.msi` installer from [go.dev/dl](https://go.dev/dl/)
  and run it.
- **Linux** — follow [go.dev/doc/install](https://go.dev/doc/install) (download the
  tarball and unpack it to `/usr/local`), or use your package manager.

Then **open a brand‑new terminal window** and check it worked:
```bash
go version
```
You should see something like `go version go1.26.4`. You need **Go 1.26 or newer**.

> 💡 If you instead see `command not found: go`, just close the terminal and open a
> fresh one (the installer updates your PATH, but only new terminals pick it up).

### 2. Install the graphics libraries

This game uses the
[Ebitengine](https://ebitengine.org) engine, which needs a few native libraries
to open a window:

- **macOS** — install the Xcode Command Line Tools (one time):
  ```bash
  xcode-select --install
  ```
- **Windows** — nothing extra; Go alone is enough.
- **Linux (Debian/Ubuntu)** — install the OpenGL/X11/ALSA dev packages:
  ```bash
  sudo apt update && sudo apt install -y \
    gcc pkg-config libgl1-mesa-dev libxcursor-dev libxi-dev \
    libxinerama-dev libxrandr-dev libxxf86vm-dev libasound2-dev
  ```
  (Other distros: install the equivalent `mesa`, `libX*`, and `alsa-lib` dev packages.)

> The high-score database uses a **pure-Go** SQLite driver, so there's nothing
> else to install — no system SQLite needed.

### 3. Clone and run

You'll need access to the private repo (you must be invited as a collaborator,
and authenticated via the `gh` CLI or an SSH key):
```bash
git clone <your-private-repo-url>
cd snake_game
go run .
```
The first run automatically downloads the Go module dependencies (needs an
internet connection); after that it works offline. A window titled
**"Snake — Mongoose Egg Hunt"** should open — press **Space** to play.

### 4. Build a standalone binary (optional)

This makes a single double‑clickable executable so you don't need to type
`go run .` each time:
```bash
go build -o snake .
./snake
```

### 5. Run the tests (optional)
```bash
go test ./...
```

### Notes
- A `scores.db` file is created in the working directory on first run — it holds
  the local high scores and is gitignored, so it won't be committed.
- Builds are quick but not instant the first time (Ebitengine compiles some C
  via cgo on macOS/Linux); subsequent builds are cached and fast.

## Play on the web (Cloudflare Pages + D1)

The *same* Go code compiles to WebAssembly and runs in the browser. Desktop and
web share one codebase — only the score store differs (a build tag swaps SQLite
for the online leaderboard):

- **Desktop** (`go run .`) → local SQLite file `scores.db` (see `scores.go`).
- **Web** (WASM) → a global leaderboard via a same-origin API backed by
  **Cloudflare D1** (SQLite at the edge). See `scores_js.go` +
  `web/functions/api/scores.js`.

Everything for the web lives in [`web/`](web/), and hosting + the database both
run on **Cloudflare's free tier** (no cost at hobby scale).

### One-time setup
1. **Install Wrangler** (Cloudflare's CLI) and log in:
   ```bash
   npm install -g wrangler
   wrangler login
   ```
2. **Create the D1 database** and paste the printed `database_id` into
   [`web/wrangler.toml`](web/wrangler.toml):
   ```bash
   wrangler d1 create snake-scores
   ```
3. **Create the leaderboard table:**
   ```bash
   wrangler d1 execute snake-scores --remote --file=web/schema.sql
   ```

### Build & deploy (repeat on each update)
```bash
./build-web.sh                 # compiles WASM into web/  (+ copies wasm_exec.js)
cd web && wrangler pages deploy # publishes the static site + /api/scores function
```
Wrangler prints your live URL. (First deploy: it offers to create the Pages
project — accept, and make sure the D1 binding named `DB` is attached, which
`wrangler.toml` does for you.)

### Preview locally
```bash
./build-web.sh
cd web && python3 -m http.server 8080   # http://localhost:8080
```
The game runs locally; the leaderboard only lights up once deployed (it needs D1).

### Notes
- `web/snake.wasm` and `web/wasm_exec.js` are build artifacts (gitignored) —
  regenerate them with `build-web.sh`; commit the rest of `web/`.
- The web build **can't** wipe the leaderboard (the "hold DEL to reset" is
  desktop-only), and the API sanitizes every submitted score.
- Prefer CI? Point a Cloudflare Pages project at the repo with build command
  `bash build-web.sh` and output directory `web`.

## Ideas to grow into
Sound effects, more power-up types (shrink, score multiplier), and a "daily
seed" leaderboard.
