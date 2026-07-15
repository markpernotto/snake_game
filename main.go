// Snake Game - written in Go with the Ebitengine 2D game engine.
//
// Rules:
//   - You steer the snake's head (arrow keys or WASD).
//   - Eat every mongoose egg on a board to advance to the next board.
//   - Every egg looks identical, but some are special - you won't know which
//     until you bite:
//   - ROTTEN egg: you crawl slowly for a few seconds (more of them appear
//     from board 6 onward).
//   - FRENZY egg: you flash rainbow and can dash through your own tail.
//   - STRETCH egg: you grow much LONGER for a brief, dangerous while.
//   - If you dawdle, fresh eggs keep appearing in waves - faster on each board.
//   - Run into your own tail, a wall, or an obstacle and you die.
//   - Each board adds obstacles and gets faster.
//   - High scores are saved to a local SQLite database (scores.db) next to the game.
//
// Controls: Arrows/WASD steer | Space/Enter start/continue | R restart |
//
//	F fullscreen | Esc/Q quit.
package main

import (
	"fmt"
	"image/color"
	"log"
	"math/rand"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/basicfont"
)

// ---- Board geometry -------------------------------------------------------

const (
	cell = 18 // pixel size of one grid cell
	hudH = 64 // height of the heads-up display strip at the top

	// Boards grow from a small arena to a big one. The logical canvas is fixed
	// at the maximum size; smaller early boards are drawn centered inside it,
	// framed as an arena, so the window never has to resize.
	minGridW    = 24 // small intro-board width in cells
	minGridH    = 16 // small intro-board height in cells
	maxGridW    = 56 // full-size board width
	maxGridH    = 45 // full-size board height
	smallLevels = 2  // boards 1..this stay at the small intro size
	growToLevel = 6  // board reaches full size on this level

	screenW = maxGridW * cell
	screenH = maxGridH*cell + hudH

	baseMovePeriod = 12  // ticks between moves on level 1 (lower = faster; ~5 moves/sec)
	minMovePeriod  = 5   // speed cap so the fastest levels stay playable
	slowPenalty    = 6   // extra ticks-per-move while a rotten egg's effect lasts
	slowDuration   = 180 // rotten-egg slowdown length in ticks (~3s at 60 TPS)
	// Egg-effect durations. HELPFUL effects (frenzy, poison, weapon) start long
	// and SHRINK with the level toward a floor (Game.dur) - classic arcade
	// escalation. STRETCH is a detriment, so it GROWS with the level toward a cap
	// (Game.durUp). The rotten-egg slowdown stays constant so it never overstays.
	frenzyDuration     = 480 // FRENZY: ~8s on board 1, shrinking
	frenzyPerLevel     = 18
	frenzyMin          = 180
	invincibleDuration = 420 // POISON invincibility: ~7s on board 1, shrinking
	invinciblePerLevel = 20
	invincibleMin      = 180
	weaponDuration     = 810 // spread shot: ~12s when it debuts on board 4, shrinking
	weaponPerLevel     = 30
	weaponMin          = 360
	stretchDuration    = 240 // STRETCH: ~4s on board 1, GROWING (it's a detriment)
	stretchPerLevel    = 18
	stretchMax         = 480 // ...up to ~8s on later boards

	stretchBoost = 7  // segments the STRETCH egg adds (constant)
	minSnakeLen  = 3  // never shrink below this
	eggCap       = 45 // hard safety cap on total good eggs on a board
	fireRate     = 8  // ticks between shots while holding fire

	nameMax = 10 // max characters in a leaderboard name (letters + digits)

	resetHoldTicks = 120 // hold DEL this long on the menu to wipe high scores (~2s)

	demoLevel       = 3   // which board the attract-mode demo plays
	demoMaxTicks    = 900 // play the demo this long before the scores page (~15s)
	scoresPageTicks = 540 // show the high-scores page this long (~9s)

	mongooseStartLevel = 4   // the mongoose (and the weapon egg) arrive on this board
	mongooseSlowerBase = 4   // base ticks the mongoose is slower than the snake (shrinks as levels rise)
	stunTicks          = 150 // a bullet stuns the mongoose for this long (~2.5s)

	// Air support: a hidden egg arms a one-tap airstrike. After eating it you
	// have a (level-scaled) window to press B; a jet then bombs the path you were
	// on ~3s ago plus either side - clearing walls and stunning the mongoose.
	// The bombing LENGTH grows with the level; the call-in WINDOW shrinks (it's a
	// help). Friendly fire is off: your snake and your eggs are never hit.
	airEggLevel   = 4   // first board the air-support egg appears on
	airDelay      = 180 // bomb the path you were on this long ago (~3s)
	airWindowBase = 600 // call-in window: ~10s on the debut board, shrinking
	airWindowPer  = 30
	airWindowMin  = 240
	airStun       = 300 // how long the airstrike stuns the mongoose (~5s)
	jetDuration   = 72  // jet fly-over animation length (~1.2s)
	maxTrail      = airDelay + 120

	// Egg waves - deliberately gentle so clearing a board stays fun. Boards 1-2
	// have no waves at all (a calm warm-up); they kick in from waveStartLevel.
	waveStartLevel = 5    // first board that gets egg waves
	waveBatch      = 2    // good eggs added each time a wave fires
	waveBaseTime   = 1200 // ticks before the first wave once waves begin (~20s)
	waveStep       = 60   // each board shortens the wave timer by this many ticks
	waveMinTime    = 420  // fastest wave cadence (~7s)
	waveCeiling    = 16   // stop adding eggs once this many are already on the board
)

// ---- Palette --------------------------------------------------------------

var (
	colBG      = color.RGBA{0x12, 0x16, 0x1f, 0xff}
	colGrid    = color.RGBA{0x1b, 0x21, 0x2e, 0xff}
	colHUD     = color.RGBA{0x0c, 0x0f, 0x16, 0xff}
	colSnake   = color.RGBA{0x4a, 0xde, 0x80, 0xff}
	colSnakeHd = color.RGBA{0xa7, 0xf3, 0xd0, 0xff}
	colEgg     = color.RGBA{0xfd, 0xe0, 0x47, 0xff} // every edible egg looks like this
	colWall    = color.RGBA{0x47, 0x55, 0x69, 0xff}
	colText    = color.RGBA{0xe2, 0xe8, 0xf0, 0xff}
	colTextDim = color.RGBA{0x94, 0xa3, 0xb8, 0xff}
	colDanger  = color.RGBA{0xf8, 0x71, 0x71, 0xff}

	colMongoose = color.RGBA{0xea, 0x96, 0x0c, 0xff} // amber hunter
	colMongEye  = color.RGBA{0x1a, 0x0f, 0x00, 0xff}
	colRed      = color.RGBA{0xef, 0x44, 0x44, 0xff} // poison / invincible snake
	colFrame    = color.RGBA{0x33, 0x41, 0x55, 0xff} // arena border
	colBullet   = color.RGBA{0xff, 0xd1, 0x66, 0xff} // spread-shot projectiles
	colStun     = color.RGBA{0xcb, 0xd5, 0xe1, 0xff} // dazed/stunned mongoose
	colJet      = color.RGBA{0xd1, 0xd9, 0xe6, 0xff} // airstrike jet
	colExplo    = color.RGBA{0xff, 0x8a, 0x3c, 0xff} // bomb blast

	// rainbow drives the multicolor flashing snake during a frenzy.
	rainbow = []color.RGBA{
		{0xff, 0x5c, 0x5c, 0xff}, {0xff, 0xa5, 0x4c, 0xff}, {0xfd, 0xe0, 0x47, 0xff},
		{0x4a, 0xde, 0x80, 0xff}, {0x22, 0xd3, 0xee, 0xff}, {0xa7, 0x8b, 0xfa, 0xff},
		{0xf4, 0x72, 0xb6, 0xff},
	}
)

// ---- Types ----------------------------------------------------------------

type point struct{ x, y int }

func (p point) add(d point) point { return point{p.x + d.x, p.y + d.y} }

var (
	dirUp    = point{0, -1}
	dirDown  = point{0, 1}
	dirLeft  = point{-1, 0}
	dirRight = point{1, 0}
)

type gameState int

const (
	stateMenu gameState = iota
	statePlay
	stateLevelDone
	stateEnterName
	stateDead
)

// weaponKind is the snake's currently-held Space-activated weapon. Weapons do
// not stack (Contra-style): eating a weapon egg replaces whatever you held.
type weaponKind int

const (
	weaponNone   weaponKind = iota
	weaponSpread            // hold SPACE to fire a 3-way spread
	weaponAir               // tap SPACE to call an airstrike
)

// rect is a grid-space rectangle used to describe obstacle layouts.
type rect struct{ x, y, w, h int }

// bullet is a spread-shot projectile travelling across the grid.
type bullet struct {
	pos point
	dir point
}

// ---- Game -----------------------------------------------------------------

type Game struct {
	state gameState

	snake   []point // head is index 0
	dir     point   // current heading
	nextDir point   // queued heading for the next step

	gridW int     // current board width in cells (grows with the level)
	gridH int     // current board height in cells
	offX  float32 // pixel offset of the board within the fixed canvas
	offY  float32

	eggs        []point // remaining good (mongoose) eggs - clear them all to advance
	badEggs     []point // rotten eggs, visually identical to the good ones
	powerUps    []point // frenzy eggs (also look identical)
	stretchEggs []point // stretch eggs that make you temporarily longer
	poisonEggs  []point // poison eggs that turn you red & invincible
	weaponEggs  []point // spread-shot eggs that arm your head with bullets
	airEggs     []point // air-support eggs that arm a one-tap airstrike
	walls       []point

	weapon       weaponKind // the currently-held SPACE weapon (none/spread/air)
	weaponTimer  int        // ticks left on the held weapon
	fireCooldown int        // ticks until the next spread shot can fire
	bullets      []bullet   // spread-shot projectiles in flight

	trail     []point // recent head positions, for "the path you were on 3s ago"
	jetTimer  int     // ticks left of the airstrike jet fly-over
	jetDir    point   // direction the jet flies
	jetAnchor point   // grid cell the jet passes over
	bombCells []point // cells currently exploding from the airstrike

	mongoose      point // the roaming hunter
	mongooseAlive bool
	mongooseTick  int
	mongooseStun  int // ticks the mongoose is stunned (frozen & harmless)

	level     int
	score     int
	bestScore int

	initials     string // initials being typed in after a high score
	pendingScore int    // score awaiting an initials entry
	pendingLevel int    // board reached, awaiting an initials entry
	resetHold    int    // ticks DEL has been held to clear high scores

	demo          bool // true while the attract-mode demo is auto-playing
	demoTimer     int  // ticks the current demo has run
	attractScores bool // true while the attract loop shows the high-scores page
	attractTimer  int  // ticks the high-scores page has shown

	moveTick    int
	movePeriod  int
	slowTimer   int
	frenzyTimer int
	frame       int // free-running animation counter

	growthPending   int // segments still to add (keeps the tail for N steps)
	shrinkPending   int // extra tail segments to drop (stretch wearing off)
	stretchLen      int // currently active temporary length
	stretchTimer    int // ticks left before the stretch wears off
	invincibleTimer int // ticks left of poison-red invincibility
	waveTimer       int // ticks until the next wave of eggs appears

	announce      string      // transient pickup banner text
	announceClr   color.Color // its color
	announceTimer int         // ticks the banner stays up

	scores *ScoreStore
}

// setAnnounce flashes a short banner across the top of the board.
func (g *Game) setAnnounce(s string, c color.Color) {
	g.announce, g.announceClr, g.announceTimer = s, c, 150
}

// ---- Level setup ----------------------------------------------------------

func (g *Game) startGame() {
	g.demo = false
	g.level = 1
	g.score = 0
	g.setupLevel()
	g.state = statePlay
}

// startDemo sets up the attract-mode demo: a fresh board the auto-pilot plays
// behind the title screen.
func (g *Game) startDemo() {
	g.demo = true
	g.attractScores = false
	g.level = demoLevel
	g.score = 0
	g.setupLevel()
	g.demoTimer = 0
	g.state = stateMenu
}

// showScoresPage switches the attract loop to the static high-scores page.
func (g *Game) showScoresPage() {
	g.attractScores = true
	g.attractTimer = 0
	g.state = stateMenu
}

// boardDims returns the grid size for a level. The first smallLevels boards
// stay at the small intro size, then it grows to full size by growToLevel.
func boardDims(level int) (int, int) {
	if level <= smallLevels {
		return minGridW, minGridH
	}
	t := float64(level-smallLevels) / float64(growToLevel-smallLevels)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	w := minGridW + int(t*float64(maxGridW-minGridW))
	h := minGridH + int(t*float64(maxGridH-minGridH))
	return w, h
}

// applyBoardSize sets the current board dimensions and centers it in the canvas.
func (g *Game) applyBoardSize(level int) {
	g.gridW, g.gridH = boardDims(level)
	g.offX = float32((screenW - g.gridW*cell) / 2)
	g.offY = float32(hudH + (screenH-hudH-g.gridH*cell)/2)
}

func (g *Game) setupLevel() {
	g.applyBoardSize(g.level)

	// Snake starts mid-height near the left, three segments long, heading right.
	head := point{6, g.gridH / 2}
	g.snake = []point{head, {head.x - 1, head.y}, {head.x - 2, head.y}}
	g.dir = dirRight
	g.nextDir = dirRight

	g.walls = g.buildWalls()

	// Speed scales up with the level, then caps.
	g.movePeriod = baseMovePeriod - (g.level - 1)
	if g.movePeriod < minMovePeriod {
		g.movePeriod = minMovePeriod
	}
	g.moveTick = 0
	g.slowTimer = 0
	g.frenzyTimer = 0
	g.growthPending = 0
	g.shrinkPending = 0
	g.stretchLen = 0
	g.stretchTimer = 0
	g.invincibleTimer = 0
	g.weapon = weaponNone
	g.weaponTimer = 0
	g.fireCooldown = 0
	g.bullets = nil
	g.trail = nil
	g.jetTimer = 0
	g.bombCells = nil
	g.announceTimer = 0
	g.waveTimer = waveInterval(g.level)

	// Lay out the eggs on free cells.
	free := g.freeCells()
	rand.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })

	goodCount := 5 + 2*g.level
	if goodCount > 28 {
		goodCount = 28
	}

	g.eggs = takeCells(&free, goodCount)
	g.badEggs = takeCells(&free, numBadEggs(g.level))
	g.powerUps = takeCells(&free, 1)
	g.stretchEggs = takeCells(&free, 1)
	poisonCount := 0
	if g.level >= 2 {
		poisonCount = 1
	}
	g.poisonEggs = takeCells(&free, poisonCount)

	// The mongoose joins the hunt on later boards, spawning as far from the
	// snake as possible so you get a moment to react. The weapon egg shows up
	// at the same time, so you always have a way to deal with it.
	g.mongooseAlive = g.level >= mongooseStartLevel
	g.mongooseTick = 0
	g.mongooseStun = 0
	weaponCount := 0
	if g.mongooseAlive {
		g.mongoose = g.spawnMongoose()
		weaponCount = 1
	}
	g.weaponEggs = takeCells(&free, weaponCount)
	airCount := 0
	if g.level >= airEggLevel {
		airCount = 1
	}
	g.airEggs = takeCells(&free, airCount)
}

// spawnMongoose picks the free cell farthest from the snake's head.
func (g *Game) spawnMongoose() point {
	head := g.snake[0]
	best := point{g.gridW - 2, g.gridH - 2}
	bestDist := -1
	for _, c := range g.freeCells() {
		d := abs(c.x-head.x) + abs(c.y-head.y)
		if d > bestDist {
			bestDist, best = d, c
		}
	}
	return best
}

// waveInterval is how long you have before fresh eggs appear, shrinking on
// each board so higher levels pile on pressure faster. Measured from the first
// board that actually has waves.
func waveInterval(level int) int {
	t := waveBaseTime - waveStep*(level-waveStartLevel)
	if t < waveMinTime {
		t = waveMinTime
	}
	return t
}

// numBadEggs returns how many rotten eggs hide on a board. One through level 5,
// then one more each level, capped at four.
func numBadEggs(level int) int {
	n := 1
	if level > 5 {
		n = 1 + (level - 5)
	}
	if n > 4 {
		n = 4
	}
	return n
}

// takeCells pops up to n cells off the front of free and returns them.
func takeCells(free *[]point, n int) []point {
	if n > len(*free) {
		n = len(*free)
	}
	out := append([]point(nil), (*free)[:n]...)
	*free = (*free)[n:]
	return out
}

// buildWalls picks one of several obstacle patterns based on the level and
// scales it to the current board size. Patterns cycle, so each board looks
// different from the last. The snake's spawn area is always carved clear.
func (g *Game) buildWalls() []point {
	if g.level <= smallLevels {
		return nil // simple open boards to learn the ropes
	}
	var rects []rect
	switch (g.level - smallLevels - 1) % 5 {
	case 0:
		rects = g.pillars()
	case 1:
		rects = g.rails()
	case 2:
		rects = g.rooms()
	case 3:
		rects = g.lattice()
	case 4:
		rects = g.cross()
	}
	return g.rectsToWalls(rects)
}

// pillars: three vertical bars, each split by a gap so the board stays open.
func (g *Game) pillars() []rect {
	var rs []rect
	gap := g.gridH / 4
	topEnd := g.gridH/2 - gap/2
	botStart := g.gridH/2 + gap/2
	for _, x := range []int{g.gridW / 4, g.gridW / 2, 3 * g.gridW / 4} {
		rs = append(rs, rect{x, 3, 2, topEnd - 3})
		rs = append(rs, rect{x, botStart, 2, g.gridH - 3 - botStart})
	}
	return rs
}

// rails: two horizontal bars (upper and lower) with a centered gap each.
func (g *Game) rails() []rect {
	var rs []rect
	gap := g.gridW / 4
	leftEnd := g.gridW/2 - gap/2
	rightStart := g.gridW/2 + gap/2
	for _, y := range []int{g.gridH / 4, 3 * g.gridH / 4} {
		rs = append(rs, rect{3, y, leftEnd - 3, 2})
		rs = append(rs, rect{rightStart, y, g.gridW - 3 - rightStart, 2})
	}
	return rs
}

// rooms: four solid blocks, one per quadrant.
func (g *Game) rooms() []rect {
	bw := g.gridW / 7
	bh := g.gridH / 7
	return []rect{
		{g.gridW/4 - bw/2, g.gridH/4 - bh/2, bw, bh},
		{3*g.gridW/4 - bw/2, g.gridH/4 - bh/2, bw, bh},
		{g.gridW/4 - bw/2, 3*g.gridH/4 - bh/2, bw, bh},
		{3*g.gridW/4 - bw/2, 3*g.gridH/4 - bh/2, bw, bh},
	}
}

// lattice: a regular field of small 2x2 posts.
func (g *Game) lattice() []rect {
	var rs []rect
	sx := maxi(g.gridW/8, 3)
	sy := maxi(g.gridH/8, 3)
	for x := sx; x < g.gridW-2; x += sx {
		for y := sy; y < g.gridH-2; y += sy {
			rs = append(rs, rect{x, y, 2, 2})
		}
	}
	return rs
}

// cross: a big plus sign with a clear hole in the middle.
func (g *Game) cross() []rect {
	cx, cy := g.gridW/2, g.gridH/2
	hole := 4
	return []rect{
		{cx, 4, 2, cy - hole - 4},
		{cx, cy + hole, 2, g.gridH - 4 - (cy + hole)},
		{4, cy, cx - hole - 4, 2},
		{cx + hole, cy, g.gridW - 4 - (cx + hole), 2},
	}
}

// inSpawnZone protects the snake's starting lane (left-center) from walls.
func (g *Game) inSpawnZone(p point) bool {
	return p.x <= 14 && p.y >= g.gridH/2-3 && p.y <= g.gridH/2+3
}

// rectsToWalls expands rectangles into cells, clipped to the board and with
// the spawn zone carved out.
func (g *Game) rectsToWalls(rects []rect) []point {
	var walls []point
	for _, r := range rects {
		for dx := 0; dx < r.w; dx++ {
			for dy := 0; dy < r.h; dy++ {
				p := point{r.x + dx, r.y + dy}
				if p.x < 0 || p.x >= g.gridW || p.y < 0 || p.y >= g.gridH || g.inSpawnZone(p) {
					continue
				}
				walls = append(walls, p)
			}
		}
	}
	return walls
}

// freeCells returns every cell not occupied by the snake, walls, or existing
// eggs - with a little breathing room ahead of the snake's head.
func (g *Game) freeCells() []point {
	occupied := map[point]bool{}
	for _, s := range g.snake {
		occupied[s] = true
	}
	for i := 1; i <= 3; i++ {
		occupied[point{g.snake[0].x + i, g.snake[0].y}] = true
	}
	for _, w := range g.walls {
		occupied[w] = true
	}
	for _, e := range g.eggs {
		occupied[e] = true
	}
	for _, e := range g.badEggs {
		occupied[e] = true
	}
	for _, e := range g.powerUps {
		occupied[e] = true
	}
	for _, e := range g.stretchEggs {
		occupied[e] = true
	}
	for _, e := range g.poisonEggs {
		occupied[e] = true
	}
	for _, e := range g.weaponEggs {
		occupied[e] = true
	}
	for _, e := range g.airEggs {
		occupied[e] = true
	}
	if g.mongooseAlive {
		occupied[g.mongoose] = true
	}
	var free []point
	for y := 0; y < g.gridH; y++ {
		for x := 0; x < g.gridW; x++ {
			p := point{x, y}
			if !occupied[p] {
				free = append(free, p)
			}
		}
	}
	return free
}

// ---- Update loop ----------------------------------------------------------

func (g *Game) Update() error {
	g.frame++

	// While entering initials, the keyboard is for typing - don't let the
	// global quit/fullscreen shortcuts steal letters like Q.
	if g.state == stateEnterName {
		g.handleNameEntry()
		return nil
	}

	// Global keys - easy to quit from anywhere (desktop only; on the web there's
	// no program to quit, so these do nothing but toggle fullscreen off).
	if canQuit && inpututil.IsKeyJustPressed(ebiten.KeyQ) {
		return ebiten.Termination
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		if ebiten.IsFullscreen() {
			ebiten.SetFullscreen(false) // first Esc leaves fullscreen...
		} else if canQuit {
			return ebiten.Termination // ...next one quits.
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF) || inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}

	switch g.state {
	case stateMenu:
		g.handleScoreReset()
		if anyStartKey() {
			g.startGame()
			return nil
		}
		// Attract loop: auto-played demo, then a high-scores page, then repeat.
		if g.attractScores {
			g.attractTimer++
			if g.attractTimer >= scoresPageTicks {
				g.startDemo()
			}
		} else {
			g.autoPilot()
			g.tick()
			g.demoTimer++
			if g.state != stateMenu || g.demoTimer >= demoMaxTicks {
				g.showScoresPage()
			}
		}
	case statePlay:
		// Cheat: press a number key (1-9) to jump straight to that board.
		for k := ebiten.KeyDigit1; k <= ebiten.KeyDigit9; k++ {
			if inpututil.IsKeyJustPressed(k) {
				g.level = 1 + int(k-ebiten.KeyDigit1)
				g.setupLevel()
				return nil
			}
		}
		g.handleSteering()
		g.tick()
	case stateLevelDone:
		if anyStartKey() {
			g.level++
			g.setupLevel()
			g.state = statePlay
		}
	case stateDead:
		g.handleScoreReset()
		if inpututil.IsKeyJustPressed(ebiten.KeyR) || anyStartKey() {
			g.startGame()
		}
	}
	return nil
}

// handleScoreReset wipes the leaderboard when DEL (or Backspace) is held for
// resetHoldTicks. Releasing early cancels, so it can't happen by accident.
func (g *Game) handleScoreReset() {
	if !canResetScores {
		return // web build: the global leaderboard can't be wiped from the game
	}
	if ebiten.IsKeyPressed(ebiten.KeyDelete) || ebiten.IsKeyPressed(ebiten.KeyBackspace) {
		g.resetHold++
		if g.resetHold >= resetHoldTicks {
			g.scores.Clear()
			g.bestScore = 0
			g.resetHold = 0
		}
	} else {
		g.resetHold = 0
	}
}

// resetHintLine is the bottom-of-screen prompt / progress bar for clearing
// high scores, shown on the menu and game-over screens.
func (g *Game) resetHintLine() line {
	if !canResetScores {
		return line{"", 1, colTextDim} // no reset prompt on the web
	}
	if g.resetHold > 0 {
		filled := g.resetHold * 10 / resetHoldTicks
		if filled > 10 {
			filled = 10
		}
		bar := ""
		for i := 0; i < 10; i++ {
			if i < filled {
				bar += "#"
			} else {
				bar += "-"
			}
		}
		return line{fmt.Sprintf("Clearing high scores  [%s]", bar), 1.6, colDanger}
	}
	return line{"Hold DEL to clear high scores", 1.4, colTextDim}
}

func (g *Game) effectivePeriod() int {
	if g.slowTimer > 0 {
		return g.movePeriod + slowPenalty
	}
	return g.movePeriod
}

func (g *Game) handleSteering() {
	switch {
	case keyUp() && g.dir != dirDown:
		g.nextDir = dirUp
	case keyDown() && g.dir != dirUp:
		g.nextDir = dirDown
	case keyLeft() && g.dir != dirRight:
		g.nextDir = dirLeft
	case keyRight() && g.dir != dirLeft:
		g.nextDir = dirRight
	}
}

// tick advances one frame of gameplay. Both real play and the attract-mode demo
// run through it (the demo sets g.nextDir via autoPilot instead of the keyboard).
func (g *Game) tick() {
	g.moveTick++
	if g.moveTick >= g.effectivePeriod() {
		g.moveTick = 0
		g.step()
	}
	if g.slowTimer > 0 {
		g.slowTimer--
	}
	if g.frenzyTimer > 0 {
		g.frenzyTimer--
	}
	if g.stretchTimer > 0 {
		g.stretchTimer--
		if g.stretchTimer == 0 {
			// Stretch wore off - schedule the bonus segments to drop.
			g.shrinkPending += g.stretchLen
			g.stretchLen = 0
		}
	}
	if g.invincibleTimer > 0 {
		g.invincibleTimer--
	}
	if g.announceTimer > 0 {
		g.announceTimer--
	}
	if g.mongooseStun > 0 {
		g.mongooseStun--
	}
	if g.level >= waveStartLevel {
		g.waveTimer--
		if g.waveTimer <= 0 {
			g.spawnWave()
			g.waveTimer = waveInterval(g.level)
		}
	}
	// The mongoose hunts only while play (or the demo) is live.
	if g.state == statePlay || g.demo {
		g.moveMongoose()
		g.checkMongoose()
	}
	// Record the head's recent path (for the airstrike's "3 seconds ago").
	if len(g.snake) > 0 {
		g.trail = append(g.trail, g.snake[0])
		if len(g.trail) > maxTrail {
			g.trail = g.trail[len(g.trail)-maxTrail:]
		}
	}

	// Held weapon countdown; when it runs out, the slot empties.
	if g.weaponTimer > 0 {
		g.weaponTimer--
		if g.weaponTimer == 0 {
			g.weapon = weaponNone
		}
	}
	if g.fireCooldown > 0 {
		g.fireCooldown--
	}
	// SPACE activates whatever weapon you're holding (no stacking).
	if !g.demo && g.weaponTimer > 0 {
		switch g.weapon {
		case weaponSpread:
			if g.fireCooldown == 0 && (ebiten.IsKeyPressed(ebiten.KeySpace) || padFire()) {
				g.fire()
				g.fireCooldown = fireRate
			}
		case weaponAir:
			if inpututil.IsKeyJustPressed(ebiten.KeySpace) || padFireJustPressed() {
				g.callAirstrike()
			}
		}
	}
	if g.jetTimer > 0 {
		g.jetTimer--
		if g.jetTimer == 0 {
			g.bombCells = nil
		}
	}
	g.updateBullets()
}

// autoPilot steers the demo snake greedily toward the nearest egg while avoiding
// immediate death. It's intentionally simple - if it traps itself, the demo just
// restarts, which is fine for an attract loop.
func (g *Game) autoPilot() {
	if len(g.snake) == 0 {
		return
	}
	head := g.snake[0]
	target := g.nearestEgg()
	back := oppositeOf(g.dir)
	best := g.dir
	bestDist := 1 << 30
	found := false
	for _, d := range []point{dirUp, dirDown, dirLeft, dirRight} {
		if d == back {
			continue
		}
		np := head.add(d)
		if !g.safeCell(np) {
			continue
		}
		if dist := abs(np.x-target.x) + abs(np.y-target.y); !found || dist < bestDist {
			bestDist, best, found = dist, d, true
		}
	}
	if found {
		g.nextDir = best
	}
}

// nearestEgg returns the closest good egg to the head (or the head itself).
func (g *Game) nearestEgg() point {
	head := g.snake[0]
	target := head
	bestDist := 1 << 30
	for _, e := range g.eggs {
		if d := abs(e.x-head.x) + abs(e.y-head.y); d < bestDist {
			bestDist, target = d, e
		}
	}
	return target
}

// safeCell reports whether the demo snake can step onto p without dying.
func (g *Game) safeCell(p point) bool {
	if p.x < 0 || p.x >= g.gridW || p.y < 0 || p.y >= g.gridH {
		return false
	}
	if contains(g.walls, p) {
		return false
	}
	for i := 0; i < len(g.snake)-1; i++ { // tail cell will vacate
		if g.snake[i] == p {
			return false
		}
	}
	if g.mongooseAlive && g.mongooseStun == 0 && p == g.mongoose {
		return false
	}
	return true
}

func oppositeOf(d point) point { return point{-d.x, -d.y} }

// step advances the snake one cell and resolves collisions / eating.
func (g *Game) step() {
	g.dir = g.nextDir
	newHead := g.snake[0].add(g.dir)

	phase := g.frenzyTimer > 0 // FRENZY: phase through the level and your own tail

	// Arena edge: death normally; FRENZY wraps you to the far side instead.
	if newHead.x < 0 || newHead.x >= g.gridW || newHead.y < 0 || newHead.y >= g.gridH {
		if !phase {
			g.die()
			return
		}
		newHead.x = (newHead.x + g.gridW) % g.gridW
		newHead.y = (newHead.y + g.gridH) % g.gridH
	}
	// Obstacles: death normally; FRENZY plows straight through.
	if !phase && contains(g.walls, newHead) {
		g.die()
		return
	}
	// Self collision - the tail cell is about to vacate (and is safe) unless
	// we're growing this step. FRENZY phases through the whole body.
	willGrow := g.growthPending > 0 || contains(g.eggs, newHead) || contains(g.stretchEggs, newHead)
	if !phase {
		body := g.snake
		if !willGrow {
			body = g.snake[:len(g.snake)-1]
		}
		if contains(body, newHead) {
			g.die()
			return
		}
	}

	// Advance: push the new head on the front.
	g.snake = append([]point{newHead}, g.snake...)

	switch {
	case removeCell(&g.eggs, newHead):
		// Good mongoose egg: permanent growth + score.
		g.growthPending++
		g.score += 10 + g.level
		g.bumpBest()
		if len(g.eggs) == 0 {
			g.state = stateLevelDone
		}
	case removeCell(&g.badEggs, newHead):
		// Rotten egg: slow down; a fresh one hides elsewhere.
		g.slowTimer = slowDuration
		g.spawnOne(&g.badEggs)
		g.setAnnounce("ROTTEN EGG - SLOWED!", colDanger)
	case removeCell(&g.powerUps, newHead):
		// Frenzy: phase through walls, the arena edges, and your own tail.
		g.frenzyTimer = g.dur(frenzyDuration, frenzyPerLevel, frenzyMin)
		g.score += 25
		g.bumpBest()
		g.setAnnounce("FRENZY!  PHASE THROUGH WALLS & TAIL", colSnakeHd)
	case removeCell(&g.stretchEggs, newHead):
		// Stretch: grow much longer, briefly - then it wears off.
		g.growthPending += stretchBoost
		g.stretchLen += stretchBoost
		g.stretchTimer = g.durUp(stretchDuration, stretchPerLevel, stretchMax)
		g.score += 15
		g.bumpBest()
		g.setAnnounce("STRETCH!  YOU GREW LONGER", colSnakeHd)
	case removeCell(&g.poisonEggs, newHead):
		// Poison: turn red - the mongoose can't touch you (it flees on contact).
		// Walls, edges and your own tail are still deadly.
		g.invincibleTimer = g.dur(invincibleDuration, invinciblePerLevel, invincibleMin)
		g.score += 20
		g.bumpBest()
		g.setAnnounce("POISON!  THE MONGOOSE CAN'T CATCH YOU", colRed)
	case removeCell(&g.weaponEggs, newHead):
		// Spread shot: arm the head with bullets - hold SPACE to blast!
		g.weapon = weaponSpread
		g.weaponTimer = g.dur(weaponDuration, weaponPerLevel, weaponMin)
		g.score += 30
		g.bumpBest()
		g.setAnnounce("SPREAD SHOT!  HOLD SPACE TO FIRE", colBullet)
	case removeCell(&g.airEggs, newHead):
		// Air support: tap SPACE to bomb the path you were on 3 seconds ago.
		g.weapon = weaponAir
		g.weaponTimer = g.dur(airWindowBase, airWindowPer, airWindowMin)
		g.score += 30
		g.bumpBest()
		g.setAnnounce("AIR SUPPORT!  TAP SPACE TO STRIKE", colExplo)
	}

	// Length update: keep the tail while growth is pending; otherwise drop it,
	// plus an extra segment whenever a stretch is wearing off.
	if g.growthPending > 0 {
		g.growthPending--
	} else {
		g.snake = g.snake[:len(g.snake)-1]
		if g.shrinkPending > 0 && len(g.snake) > minSnakeLen {
			g.snake = g.snake[:len(g.snake)-1]
			g.shrinkPending--
		}
	}
}

// spawnOne adds a single egg of the given kind on a random free cell.
func (g *Game) spawnOne(dst *[]point) {
	free := g.freeCells()
	if len(free) == 0 {
		return
	}
	*dst = append(*dst, free[rand.Intn(len(free))])
}

// spawnWave drops a small batch of fresh good eggs onto the board. It backs
// off once the board already has plenty, so falling behind never snowballs.
func (g *Game) spawnWave() {
	if len(g.eggs) >= waveCeiling {
		return
	}
	free := g.freeCells()
	rand.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
	for i := 0; i < waveBatch && i < len(free) && len(g.eggs) < eggCap; i++ {
		g.eggs = append(g.eggs, free[i])
	}
}

// moveMongoose steps the hunter on its own (slower) cadence. It paths around
// walls toward the head, wandering some of the time so it stays evadable -
// growing faster and more relentless on each board. A stunned mongoose holds
// still.
func (g *Game) moveMongoose() {
	if !g.mongooseAlive || g.mongooseStun > 0 {
		return
	}
	g.mongooseTick++
	if g.mongooseTick < g.movePeriod+g.mongooseSlower() {
		return
	}
	g.mongooseTick = 0

	// Neighbouring cells it could step to.
	var valid []point
	for _, d := range []point{dirUp, dirDown, dirLeft, dirRight} {
		np := g.mongoose.add(d)
		if np.x < 0 || np.x >= g.gridW || np.y < 0 || np.y >= g.gridH || contains(g.walls, np) {
			continue
		}
		valid = append(valid, np)
	}
	if len(valid) == 0 {
		return
	}
	// Wander sometimes - less and less as levels rise (= smarter).
	if rand.Intn(g.mongooseWanderDenom()) == 0 {
		g.mongoose = valid[rand.Intn(len(valid))]
		return
	}
	if next, ok := g.mongooseNextStep(); ok {
		g.mongoose = next
	} else {
		g.mongoose = valid[rand.Intn(len(valid))]
	}
}

// mongooseSlower is how many ticks slower than the snake the mongoose moves -
// shrinking (faster) on each board past its debut.
func (g *Game) mongooseSlower() int {
	if s := mongooseSlowerBase - (g.level - mongooseStartLevel); s > 1 {
		return s
	}
	return 1
}

// mongooseWanderDenom controls randomness: a 1-in-N chance to wander instead of
// chase. N grows with the level, so higher boards wander less and hunt harder.
func (g *Game) mongooseWanderDenom() int {
	return 3 + 2*(g.level-mongooseStartLevel)
}

// mongooseNextStep breadth-first searches around the walls and returns the first
// cell on the shortest path to the snake's head.
func (g *Game) mongooseNextStep() (point, bool) {
	start, goal := g.mongoose, g.snake[0]
	if start == goal {
		return start, false
	}
	wallSet := map[point]bool{}
	for _, w := range g.walls {
		wallSet[w] = true
	}
	from := map[point]point{start: start}
	queue := []point{start}
	found := false
	for len(queue) > 0 && !found {
		cur := queue[0]
		queue = queue[1:]
		for _, d := range []point{dirUp, dirDown, dirLeft, dirRight} {
			np := cur.add(d)
			if np.x < 0 || np.x >= g.gridW || np.y < 0 || np.y >= g.gridH || wallSet[np] {
				continue
			}
			if _, ok := from[np]; ok {
				continue
			}
			from[np] = cur
			if np == goal {
				found = true
				break
			}
			queue = append(queue, np)
		}
	}
	if !found {
		return start, false
	}
	cur := goal
	for from[cur] != start {
		cur = from[cur]
	}
	return cur, true
}

// checkMongoose resolves contact between the hunter and the snake.
func (g *Game) checkMongoose() {
	if !g.mongooseAlive || g.mongooseStun > 0 || !contains(g.snake, g.mongoose) {
		return
	}
	if g.invincibleTimer > 0 {
		// Poison-red: the mongoose recoils and flees to the far side.
		g.mongoose = g.spawnMongoose()
		return
	}
	g.die()
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// fire launches a Contra-style 3-way spread from the snake's head: straight
// ahead plus the two diagonals to either side of the facing direction.
func (g *Game) fire() {
	d := g.dir
	perp := point{-d.y, d.x} // 90 deg to the heading
	for _, bd := range []point{d, d.add(perp), d.add(point{-perp.x, -perp.y})} {
		g.bullets = append(g.bullets, bullet{pos: g.snake[0], dir: bd})
	}
}

// updateBullets advances every projectile, removing those that hit a wall or
// leave the arena. A bullet that strikes the mongoose sends it fleeing.
func (g *Game) updateBullets() {
	kept := g.bullets[:0]
	for _, b := range g.bullets {
		b.pos = b.pos.add(b.dir)
		if b.pos.x < 0 || b.pos.x >= g.gridW || b.pos.y < 0 || b.pos.y >= g.gridH {
			continue
		}
		if contains(g.walls, b.pos) {
			continue
		}
		if g.mongooseAlive && b.pos == g.mongoose {
			// A hit just dazes the little fella - it freezes for a moment.
			if g.mongooseStun == 0 {
				g.mongooseStun = stunTicks
				g.score += 5
				g.setAnnounce("MONGOOSE STUNNED!", colStun)
			}
			continue // bullet absorbed
		}
		kept = append(kept, b)
	}
	g.bullets = kept
}

// airStripLen is how many cells long the airstrike bombs - growing with the
// level (more devastation the deeper you get).
func (g *Game) airStripLen() int {
	n := 8 + 2*(g.level-airEggLevel)
	if n < 8 {
		n = 8
	}
	if n > 24 {
		n = 24
	}
	return n
}

// airWidth is how many cells to either side of the path get bombed.
func (g *Game) airWidth() int {
	w := 1 + (g.level-airEggLevel)/4
	if w < 1 {
		w = 1
	}
	if w > 3 {
		w = 3
	}
	return w
}

// unitDir returns the dominant cardinal direction from b to a.
func unitDir(a, b point) point {
	dx, dy := a.x-b.x, a.y-b.y
	if abs(dx) >= abs(dy) {
		switch {
		case dx > 0:
			return dirRight
		case dx < 0:
			return dirLeft
		}
		return point{}
	}
	switch {
	case dy > 0:
		return dirDown
	case dy < 0:
		return dirUp
	}
	return point{}
}

// callAirstrike bombs a straight strip along the path the head was on ~3s ago:
// it clears walls and stuns the mongoose, but never harms the snake or eggs.
func (g *Game) callAirstrike() {
	if len(g.trail) == 0 {
		return
	}
	idx := len(g.trail) - 1 - airDelay
	if idx < 0 {
		idx = 0
	}
	anchor := g.trail[idx]
	prev := idx - 6
	if prev < 0 {
		prev = 0
	}
	dir := unitDir(g.trail[idx], g.trail[prev])
	if dir == (point{}) {
		dir = g.dir // fall back to current heading if it was sitting still
	}
	perp := point{-dir.y, dir.x}

	half := g.airStripLen() / 2
	width := g.airWidth()
	hit := map[point]bool{}
	for t := -half; t <= half; t++ {
		c := point{anchor.x + dir.x*t, anchor.y + dir.y*t}
		for w := -width; w <= width; w++ {
			b := point{c.x + perp.x*w, c.y + perp.y*w}
			if b.x >= 0 && b.x < g.gridW && b.y >= 0 && b.y < g.gridH {
				hit[b] = true
			}
		}
	}

	// Clear walls in the blast; stun the mongoose if it's caught. Snake & eggs
	// are immune - it's *your* air support.
	var keptWalls []point
	for _, wll := range g.walls {
		if !hit[wll] {
			keptWalls = append(keptWalls, wll)
		}
	}
	g.walls = keptWalls
	if g.mongooseAlive && hit[g.mongoose] {
		g.mongooseStun = airStun
	}

	g.bombCells = g.bombCells[:0]
	for c := range hit {
		g.bombCells = append(g.bombCells, c)
	}
	g.jetDir = dir
	g.jetAnchor = anchor
	g.jetTimer = jetDuration
	g.weapon = weaponNone // the strike is spent
	g.weaponTimer = 0
	g.setAnnounce("BOMBS AWAY!", colExplo)
}

func (g *Game) bumpBest() {
	if g.score > g.bestScore {
		g.bestScore = g.score
	}
}

// dur scales a HELPFUL egg-effect duration: longest on the early boards,
// shrinking toward a floor as the level climbs.
func (g *Game) dur(base, perLevel, floor int) int {
	d := base - perLevel*(g.level-1)
	if d < floor {
		d = floor
	}
	return d
}

// durUp scales a DETRIMENT's duration: shortest early, growing toward a cap as
// the level climbs (so a bad effect gets worse the deeper you go).
func (g *Game) durUp(base, perLevel, cap int) int {
	d := base + perLevel*(g.level-1)
	if d > cap {
		d = cap
	}
	return d
}

func (g *Game) die() {
	if g.demo {
		g.state = stateDead // ends the demo; the menu loop restarts it
		return
	}
	g.bumpBest()
	g.pendingScore = g.score
	g.pendingLevel = g.level
	if g.scores.Qualifies(g.score) {
		// Made the leaderboard - let the player sign it.
		g.initials = ""
		g.state = stateEnterName
		return
	}
	g.bestScore = g.scores.Best()
	g.state = stateDead
}

// handleNameEntry collects a leaderboard name - letters and numbers, so you
// can spell whatever you like - then saves the run.
func (g *Game) handleNameEntry() {
	for k := ebiten.KeyA; k <= ebiten.KeyZ; k++ {
		if inpututil.IsKeyJustPressed(k) && len(g.initials) < nameMax {
			g.initials += string(rune('A' + int(k-ebiten.KeyA)))
		}
	}
	for k := ebiten.KeyDigit0; k <= ebiten.KeyDigit9; k++ {
		if inpututil.IsKeyJustPressed(k) && len(g.initials) < nameMax {
			g.initials += string(rune('0' + int(k-ebiten.KeyDigit0)))
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) && len(g.initials) > 0 {
		g.initials = g.initials[:len(g.initials)-1]
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) ||
		inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) ||
		inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		name := g.initials
		if name == "" {
			name = "AAA"
		}
		g.scores.Save(name, g.pendingScore, g.pendingLevel)
		g.bestScore = g.scores.Best()
		g.state = stateDead
	}
}

// ---- Drawing --------------------------------------------------------------

func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(colBG)
	g.drawGrid(screen)

	switch g.state {
	case stateMenu:
		if g.attractScores {
			g.drawScoresPage(screen)
		} else {
			// Attract mode: the auto-played demo, with the title over it.
			g.drawWalls(screen)
			g.drawEggs(screen)
			g.drawMongoose(screen)
			g.drawSnake(screen)
			g.drawAttract(screen)
		}
	case statePlay:
		g.drawWalls(screen)
		g.drawEggs(screen)
		g.drawMongoose(screen)
		g.drawSnake(screen)
		g.drawBullets(screen)
		g.drawAirstrike(screen)
		g.drawHUD(screen)
		g.drawBanner(screen)
	case stateLevelDone:
		g.drawWalls(screen)
		g.drawSnake(screen)
		g.drawHUD(screen)
		g.drawCenter(screen, []line{
			{fmt.Sprintf("BOARD %d CLEARED!", g.level), 4, colSnake},
			{"", 1, colText},
			{"Next board is faster and trickier.", 2, colTextDim},
			{"Press SPACE or ENTER to continue", 2.4, colEgg},
		})
	case stateEnterName:
		g.drawWalls(screen)
		g.drawEggs(screen)
		g.drawMongoose(screen)
		g.drawSnake(screen)
		g.drawHUD(screen)
		entry := g.initials
		if len(entry) < nameMax && (g.frame/20)%2 == 0 {
			entry += "_" // blinking cursor
		}
		if entry == "" {
			entry = " "
		}
		g.drawCenter(screen, []line{
			{"NEW HIGH SCORE!", 4, colEgg},
			{"", 1, colText},
			{fmt.Sprintf("Score %d   |   Board %d", g.pendingScore, g.pendingLevel), 2, colText},
			{"", 1, colText},
			{"Enter your name", 2, colTextDim},
			{entry, 5, colSnakeHd},
			{"", 1, colText},
			{"Letters & numbers   |   Backspace to delete   |   Enter to confirm", 1.6, colTextDim},
		})
	case stateDead:
		g.drawWalls(screen)
		g.drawEggs(screen)
		g.drawMongoose(screen)
		g.drawSnake(screen)
		g.drawHUD(screen)
		lines := []line{
			{"YOU DIED", 5, colDanger},
			{"", 1, colText},
			{fmt.Sprintf("Reached board %d   |   Score %d", g.level, g.score), 2, colText},
			{"", 1, colText},
			{"HIGH SCORES", 1.8, colText},
		}
		lines = append(lines, scoreLines(g.scores.Top(leaderboardN))...)
		replay := "Press R to play again"
		if canQuit {
			replay += "   |   Esc / Q to quit"
		}
		lines = append(lines, line{"", 1, colText}, line{replay, 2, colEgg})
		lines = append(lines, g.resetHintLine())
		g.drawCenter(screen, lines)
	}
}

func (g *Game) drawGrid(screen *ebiten.Image) {
	x0, y0 := g.offX, g.offY
	w := float32(g.gridW * cell)
	h := float32(g.gridH * cell)
	for x := 0; x <= g.gridW; x++ {
		fx := x0 + float32(x*cell)
		vector.StrokeLine(screen, fx, y0, fx, y0+h, 1, colGrid, false)
	}
	for y := 0; y <= g.gridH; y++ {
		fy := y0 + float32(y*cell)
		vector.StrokeLine(screen, x0, fy, x0+w, fy, 1, colGrid, false)
	}
	// Frame the arena so the smaller early boards read as intentional.
	vector.StrokeRect(screen, x0, y0, w, h, 2, colFrame, false)
}

func (g *Game) drawWalls(screen *ebiten.Image) {
	for _, wll := range g.walls {
		px, py := g.cellTopLeft(wll)
		vector.DrawFilledRect(screen, px+1, py+1, cell-2, cell-2, colWall, false)
	}
}

func (g *Game) drawEggs(screen *ebiten.Image) {
	// Every egg - good, rotten, frenzy, stretch, poison, weapon - looks
	// identical. That's the whole point: you never know what you're biting into.
	r := float32(cell)/2 - 3
	for _, group := range [][]point{g.eggs, g.badEggs, g.powerUps, g.stretchEggs, g.poisonEggs, g.weaponEggs, g.airEggs} {
		for _, e := range group {
			g.drawEgg(screen, e, colEgg, r)
		}
	}
}

func (g *Game) drawBullets(screen *ebiten.Image) {
	for _, b := range g.bullets {
		px, py := g.cellTopLeft(b.pos)
		vector.DrawFilledCircle(screen, px+float32(cell)/2, py+float32(cell)/2, float32(cell)/4, colBullet, true)
	}
}

func (g *Game) drawSnake(screen *ebiten.Image) {
	red := g.invincibleTimer > 0
	flash := g.frenzyTimer > 0
	for i := len(g.snake) - 1; i >= 0; i-- {
		var c color.Color
		switch {
		case red:
			// Pulse between red and light to scream "invincible!".
			if (g.frame/4)%2 == 0 {
				c = colRed
			} else {
				c = colSnakeHd
			}
		case flash:
			c = rainbow[(g.frame/3+i)%len(rainbow)]
		case i == 0:
			c = colSnakeHd
		default:
			c = colSnake
		}
		px, py := g.cellTopLeft(g.snake[i])
		vector.DrawFilledRect(screen, px+2, py+2, cell-4, cell-4, c, false)
	}
	// While the spread shot is armed, mark the head with a glowing muzzle.
	if g.weapon == weaponSpread && g.weaponTimer > 0 {
		hx, hy := g.cellTopLeft(g.snake[0])
		vector.DrawFilledCircle(screen, hx+float32(cell)/2, hy+float32(cell)/2, float32(cell)/3, colBullet, true)
	}
}

// drawAirstrike renders the bomb blasts and the jet during a fly-over.
func (g *Game) drawAirstrike(screen *ebiten.Image) {
	if g.jetTimer <= 0 {
		return
	}
	prog := float64(jetDuration-g.jetTimer) / float64(jetDuration) // 0..1

	// Explosion blooms on every bombed cell.
	alpha := uint8(255 * (1 - prog))
	for _, c := range g.bombCells {
		px, py := g.cellTopLeft(c)
		cx, cy := px+float32(cell)/2, py+float32(cell)/2
		r := float32(cell) * (0.3 + 0.5*float32(prog))
		vector.DrawFilledCircle(screen, cx, cy, r, color.RGBA{colExplo.R, colExplo.G, colExplo.B, alpha}, true)
		vector.DrawFilledCircle(screen, cx, cy, r*0.5, color.RGBA{0xff, 0xf2, 0xcc, alpha}, true)
	}

	// The jet, flying straight along the strike line through the anchor.
	ax, ay := g.cellTopLeft(g.jetAnchor)
	var jx, jy float32
	if g.jetDir.x != 0 {
		x0, x1 := float32(-2*cell), float32(screenW+2*cell)
		if g.jetDir.x < 0 {
			x0, x1 = x1, x0
		}
		jx = x0 + (x1-x0)*float32(prog)
		jy = ay + float32(cell)/2
	} else {
		y0, y1 := float32(-2*cell), float32(screenH+2*cell)
		if g.jetDir.y < 0 {
			y0, y1 = y1, y0
		}
		jy = y0 + (y1-y0)*float32(prog)
		jx = ax + float32(cell)/2
	}
	g.drawJet(screen, jx, jy, g.jetDir)
}

// drawJet draws a small stylized jet centered at (cx,cy) flying along dir.
func (g *Game) drawJet(screen *ebiten.Image, cx, cy float32, dir point) {
	c := float32(cell)
	if dir.x != 0 { // horizontal jet
		nose := cx + sign(dir.x)*c                                                                  // pointed front
		vector.DrawFilledRect(screen, cx-c, cy-c*0.18, 2*c, c*0.36, colJet, false)                  // fuselage
		vector.DrawFilledRect(screen, cx-c*0.2, cy-c*0.7, c*0.4, c*1.4, colJet, false)              // wings
		vector.DrawFilledRect(screen, cx-sign(dir.x)*c*0.9, cy-c*0.45, c*0.3, c*0.9, colJet, false) // tail
		vector.DrawFilledCircle(screen, nose, cy, c*0.2, colJet, true)
	} else { // vertical jet
		nose := cy + sign(dir.y)*c
		vector.DrawFilledRect(screen, cx-c*0.18, cy-c, c*0.36, 2*c, colJet, false)
		vector.DrawFilledRect(screen, cx-c*0.7, cy-c*0.2, c*1.4, c*0.4, colJet, false)
		vector.DrawFilledRect(screen, cx-c*0.45, cy-sign(dir.y)*c*0.9, c*0.9, c*0.3, colJet, false)
		vector.DrawFilledCircle(screen, cx, nose, c*0.2, colJet, true)
	}
}

func sign(n int) float32 {
	if n < 0 {
		return -1
	}
	return 1
}

// drawBanner shows the transient pickup announcement near the top of the board.
func (g *Game) drawBanner(screen *ebiten.Image) {
	if g.announceTimer <= 0 || g.announce == "" {
		return
	}
	const scale = 2.6
	w, _ := text.Measure(g.announce, face, 0)
	x := (float64(screenW) - w*scale) / 2
	drawText(screen, g.announce, x, float64(hudH)+16, scale, g.announceClr)
}

// drawCentered draws a single horizontally-centered line of text.
func drawCentered(dst *ebiten.Image, s string, y, scale float64, c color.Color) {
	w, _ := text.Measure(s, face, 0)
	drawText(dst, s, (float64(screenW)-w*scale)/2, y, scale, c)
}

// drawTitleBand paints the shared "SNAKE GAME!" title band across the top, used
// by both the demo title screen and the high-scores page so the branding stays
// consistent.
func (g *Game) drawTitleBand(screen *ebiten.Image) {
	vector.DrawFilledRect(screen, 0, 0, screenW, 164, color.RGBA{0x0a, 0x0d, 0x14, 0xdd}, false)
	drawCentered(screen, "SNAKE GAME!", 26, 6, colSnake)
	drawCentered(screen, "Mongoose Egg Hunt", 122, 2, colTextDim)
}

// drawAttract paints the title over the looping demo: the title band up top and
// a band below with a blinking prompt, the top-3 scores, and the reset hint.
func (g *Game) drawAttract(screen *ebiten.Image) {
	g.drawTitleBand(screen)

	// Bottom band: prompt, top-3 scores, reset hint.
	const bandH = 196
	by := float64(screenH - bandH)
	vector.DrawFilledRect(screen, 0, float32(by), screenW, bandH, color.RGBA{0x0a, 0x0d, 0x14, 0xdd}, false)
	if (g.frame/30)%2 == 0 {
		drawCentered(screen, "PRESS SPACE TO START", by+14, 2.4, colEgg)
	}
	y := by + 62
	if top := g.scores.Top(3); len(top) == 0 {
		drawCentered(screen, "No scores yet - be the first!", y, 1.6, colTextDim)
	} else {
		for i, r := range top {
			drawCentered(screen, fmt.Sprintf("%d.  %-8s %6d  board %d", i+1, nameOr(r.Initials), r.Score, r.Level), y, 1.6, colText)
			y += 28
		}
	}
	hint := g.resetHintLine()
	drawCentered(screen, hint.s, float64(screenH)-24, hint.scale, hint.clr)
}

// drawScoresPage is the cycling, static high-scores screen in the attract loop.
// It keeps the same title band as the demo screen, then lists the full board.
func (g *Game) drawScoresPage(screen *ebiten.Image) {
	// Dim the playfield so the page reads cleanly, then the shared title band.
	vector.DrawFilledRect(screen, 0, hudH, screenW, screenH-hudH, color.RGBA{0, 0, 0, 0xc0}, false)
	g.drawTitleBand(screen)

	drawCentered(screen, "HIGH SCORES", 196, 3, colEgg)
	y := 262.0
	rows := g.scores.Top(leaderboardN)
	if len(rows) == 0 {
		drawCentered(screen, "No scores yet - be the first!", y, 1.8, colTextDim)
	} else {
		for i, r := range rows {
			drawCentered(screen, fmt.Sprintf("%2d.  %-10s %6d   board %d", i+1, nameOr(r.Initials), r.Score, r.Level), y, 1.8, colText)
			y += 34
		}
	}
	if (g.frame/30)%2 == 0 {
		drawCentered(screen, "PRESS SPACE TO START", float64(screenH)-48, 2.2, colSnake)
	}
}

func nameOr(s string) string {
	if s == "" {
		return "---"
	}
	return s
}

func (g *Game) drawMongoose(screen *ebiten.Image) {
	if !g.mongooseAlive {
		return
	}
	px, py := g.cellTopLeft(g.mongoose)
	body := colMongoose
	if g.mongooseStun > 0 {
		body = colStun // dazed and pale
	}
	vector.DrawFilledRect(screen, px+2, py+2, cell-4, cell-4, body, false)
	r := float32(cell) / 9
	vector.DrawFilledCircle(screen, px+float32(cell)*0.36, py+float32(cell)*0.4, r, colMongEye, true)
	vector.DrawFilledCircle(screen, px+float32(cell)*0.64, py+float32(cell)*0.4, r, colMongEye, true)
	if g.mongooseStun > 0 {
		// A little spark bobbing overhead to read as "stunned".
		vector.DrawFilledCircle(screen, px+float32(cell)*0.5, py-float32(cell)*0.1, r, colText, true)
	}
}

func (g *Game) drawHUD(screen *ebiten.Image) {
	vector.DrawFilledRect(screen, 0, 0, screenW, hudH, colHUD, false)
	drawText(screen, fmt.Sprintf("BOARD %d", maxi(g.level, 1)), 16, 16, 2.2, colText)
	drawText(screen, fmt.Sprintf("SCORE %d", g.score), 180, 16, 2.2, colEgg)
	if g.state == statePlay || g.state == stateLevelDone {
		drawText(screen, fmt.Sprintf("EGGS %d", len(g.eggs)), 380, 16, 2.2, colSnake)
		if g.level >= waveStartLevel {
			drawText(screen, fmt.Sprintf("WAVE %ds", (g.waveTimer+59)/60), 520, 16, 2.2, colTextDim)
		}
	}

	// Active power-up/penalty chips, laid out right-to-left.
	type chip struct {
		txt string
		clr color.Color
	}
	var chips []chip
	switch g.weapon {
	case weaponSpread:
		chips = append(chips, chip{"ARMED-SPACE", colBullet})
	case weaponAir:
		chips = append(chips, chip{fmt.Sprintf("AIRSTRIKE-SPACE %ds", (g.weaponTimer+59)/60), colExplo})
	}
	if g.invincibleTimer > 0 {
		chips = append(chips, chip{"POISON", colRed})
	}
	if g.frenzyTimer > 0 {
		chips = append(chips, chip{"FRENZY", rainbow[(g.frame/3)%len(rainbow)]})
	}
	if g.stretchLen > 0 {
		chips = append(chips, chip{"STRETCH", colSnakeHd})
	}
	if g.slowTimer > 0 {
		chips = append(chips, chip{"SLOWED", colDanger})
	}
	x := 720.0
	for _, c := range chips {
		drawText(screen, c.txt, x, 18, 1.9, c.clr)
		w, _ := text.Measure(c.txt, face, 0)
		x += w*1.9 + 18
	}
}

// line is a single row of centered text with a size multiplier and color.
type line struct {
	s     string
	scale float64
	clr   color.Color
}

func (g *Game) drawCenter(screen *ebiten.Image, lines []line) {
	vector.DrawFilledRect(screen, 0, hudH, screenW, screenH-hudH, color.RGBA{0, 0, 0, 0xc0}, false)
	total := 0.0
	for _, ln := range lines {
		total += 16*ln.scale + 8
	}
	y := float64(hudH) + (float64(screenH-hudH)-total)/2
	for _, ln := range lines {
		w, _ := text.Measure(ln.s, face, 0)
		x := (float64(screenW) - w*ln.scale) / 2
		drawText(screen, ln.s, x, y, ln.scale, ln.clr)
		y += 16*ln.scale + 8
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenW, screenH
}

// ---- Drawing helpers ------------------------------------------------------

func (g *Game) cellTopLeft(p point) (float32, float32) {
	return g.offX + float32(p.x*cell), g.offY + float32(p.y*cell)
}

func (g *Game) drawEgg(screen *ebiten.Image, p point, c color.Color, r float32) {
	px, py := g.cellTopLeft(p)
	cx := px + float32(cell)/2
	cy := py + float32(cell)/2
	vector.DrawFilledCircle(screen, cx, cy, r, c, true)
}

// scoreLines renders the high-score table as centered text rows.
func scoreLines(rows []ScoreRow) []line {
	if len(rows) == 0 {
		return []line{{"No scores yet - be the first!", 1.6, colTextDim}}
	}
	var ls []line
	for i, r := range rows {
		init := r.Initials
		if init == "" {
			init = "---"
		}
		ls = append(ls, line{
			fmt.Sprintf("%2d.  %-10s  %6d   board %d", i+1, init, r.Score, r.Level),
			1.6, colText,
		})
	}
	return ls
}

var face = text.NewGoXFace(basicfont.Face7x13)

func drawText(dst *ebiten.Image, s string, x, y, scale float64, clr color.Color) {
	op := &text.DrawOptions{}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(clr)
	text.Draw(dst, s, face, op)
}

func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// contains reports whether p is in cells.
func contains(cells []point, p point) bool {
	for _, c := range cells {
		if c == p {
			return true
		}
	}
	return false
}

// removeCell removes the first occurrence of p from *cells, reporting success.
func removeCell(cells *[]point, p point) bool {
	for i, c := range *cells {
		if c == p {
			*cells = append((*cells)[:i], (*cells)[i+1:]...)
			return true
		}
	}
	return false
}

// ---- Input helpers --------------------------------------------------------

func anyStartKey() bool {
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) ||
		inpututil.IsKeyJustPressed(ebiten.KeyEnter) ||
		inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) {
		return true
	}
	// Gamepad: A button or Start.
	if id, ok := activeGamepad(); ok {
		return inpututil.IsStandardGamepadButtonJustPressed(id, ebiten.StandardGamepadButtonRightBottom) ||
			inpututil.IsStandardGamepadButtonJustPressed(id, ebiten.StandardGamepadButtonCenterRight)
	}
	return false
}

func keyUp() bool {
	return ebiten.IsKeyPressed(ebiten.KeyArrowUp) || ebiten.IsKeyPressed(ebiten.KeyW) || padDir(0, -1)
}
func keyDown() bool {
	return ebiten.IsKeyPressed(ebiten.KeyArrowDown) || ebiten.IsKeyPressed(ebiten.KeyS) || padDir(0, 1)
}
func keyLeft() bool {
	return ebiten.IsKeyPressed(ebiten.KeyArrowLeft) || ebiten.IsKeyPressed(ebiten.KeyA) || padDir(-1, 0)
}
func keyRight() bool {
	return ebiten.IsKeyPressed(ebiten.KeyArrowRight) || ebiten.IsKeyPressed(ebiten.KeyD) || padDir(1, 0)
}

// ---- Gamepad (Xbox / PlayStation / MFi) -----------------------------------

// activeGamepad returns the first connected controller, if any.
func activeGamepad() (ebiten.GamepadID, bool) {
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		return id, true
	}
	return 0, false
}

// padDir reports whether the left stick or D-pad is pushed in direction (dx,dy).
func padDir(dx, dy int) bool {
	id, ok := activeGamepad()
	if !ok {
		return false
	}
	const deadzone = 0.5
	ax := ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickHorizontal)
	ay := ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickVertical)
	switch {
	case dx == -1:
		return ax < -deadzone || ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftLeft)
	case dx == 1:
		return ax > deadzone || ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftRight)
	case dy == -1:
		return ay < -deadzone || ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftTop)
	case dy == 1:
		return ay > deadzone || ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftBottom)
	}
	return false
}

// padFire reports whether a fire button (A, or right trigger/bumper) is held.
func padFire() bool {
	id, ok := activeGamepad()
	if !ok {
		return false
	}
	return ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonRightBottom) ||
		ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonFrontBottomRight) ||
		ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonFrontTopRight)
}

// padFireJustPressed reports a fresh A-button tap (for the one-shot airstrike).
func padFireJustPressed() bool {
	id, ok := activeGamepad()
	if !ok {
		return false
	}
	return inpututil.IsStandardGamepadButtonJustPressed(id, ebiten.StandardGamepadButtonRightBottom)
}

// ---- main -----------------------------------------------------------------

func main() {
	scores, err := OpenScores()
	if err != nil {
		log.Printf("high scores disabled (could not open database): %v", err)
	}

	g := &Game{scores: scores}
	g.bestScore = scores.Best()
	g.startDemo() // attract-mode demo plays on the title screen

	ebiten.SetWindowSize(screenW, screenH)
	ebiten.SetWindowTitle("Snake Game! - Mongoose Egg Hunt")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if err := ebiten.RunGame(g); err != nil {
		log.Fatal(err)
	}
}
