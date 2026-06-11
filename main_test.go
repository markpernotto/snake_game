package main

import "testing"

func TestBoardDimsGrow(t *testing.T) {
	w1, h1 := boardDims(1)
	if w1 != minGridW || h1 != minGridH {
		t.Fatalf("board 1 = %dx%d, want %dx%d", w1, h1, minGridW, minGridH)
	}
	w5, h5 := boardDims(growToLevel)
	if w5 != maxGridW || h5 != maxGridH {
		t.Fatalf("board %d = %dx%d, want %dx%d", growToLevel, w5, h5, maxGridW, maxGridH)
	}
	// Past the growth level it stays capped.
	w9, h9 := boardDims(9)
	if w9 != maxGridW || h9 != maxGridH {
		t.Fatalf("board 9 = %dx%d, want capped %dx%d", w9, h9, maxGridW, maxGridH)
	}
	// Monotonic non-decreasing.
	pw, ph := boardDims(1)
	for lvl := 2; lvl <= growToLevel; lvl++ {
		w, h := boardDims(lvl)
		if w < pw || h < ph {
			t.Fatalf("board %d shrank: %dx%d after %dx%d", lvl, w, h, pw, ph)
		}
		pw, ph = w, h
	}
}

func TestFireSpread(t *testing.T) {
	g := &Game{dir: dirRight, snake: []point{{5, 5}}}
	g.fire()
	if len(g.bullets) != 3 {
		t.Fatalf("expected 3 bullets, got %d", len(g.bullets))
	}
	want := map[point]bool{{1, 0}: true, {1, 1}: true, {1, -1}: true}
	for _, b := range g.bullets {
		if !want[b.dir] {
			t.Fatalf("unexpected bullet dir %+v", b.dir)
		}
		if b.pos != (point{5, 5}) {
			t.Fatalf("bullet should start at the head, got %+v", b.pos)
		}
	}
}

func TestBulletStunsMongoose(t *testing.T) {
	g := &Game{
		gridW: 10, gridH: 10,
		snake:         []point{{0, 0}},
		mongoose:      point{5, 5},
		mongooseAlive: true,
		bullets:       []bullet{{pos: point{4, 5}, dir: dirRight}},
	}
	g.updateBullets()
	if g.mongooseStun == 0 {
		t.Fatalf("mongoose should be stunned after a hit")
	}
	if g.mongoose != (point{5, 5}) {
		t.Fatalf("stunned mongoose should stay put, not flee; got %+v", g.mongoose)
	}
	if len(g.bullets) != 0 {
		t.Fatalf("bullet should be absorbed, got %d", len(g.bullets))
	}
}

func TestMongoosePathsAroundWall(t *testing.T) {
	// A vertical wall (column 2, rows 0..3) sits between the mongoose and the
	// head, with a gap at row 4. The BFS must return a real first step that is
	// adjacent to the mongoose and never walks into a wall.
	g := &Game{gridW: 5, gridH: 5, snake: []point{{0, 0}}, mongoose: point{4, 0}}
	for y := 0; y < 4; y++ {
		g.walls = append(g.walls, point{2, y})
	}
	next, ok := g.mongooseNextStep()
	if !ok {
		t.Fatal("expected a path around the wall")
	}
	manhattan := abs(next.x-g.mongoose.x) + abs(next.y-g.mongoose.y)
	if manhattan != 1 {
		t.Fatalf("next step %+v is not adjacent to the mongoose", next)
	}
	if contains(g.walls, next) {
		t.Fatalf("stepped into a wall at %+v", next)
	}
}

func TestDurScaling(t *testing.T) {
	// Durations start long and shrink toward a floor as the level climbs.
	g := &Game{level: 1}
	if got := g.dur(360, 15, 150); got != 360 {
		t.Fatalf("level 1 dur = %d, want 360", got)
	}
	g.level = 5
	if got := g.dur(360, 15, 150); got != 300 {
		t.Fatalf("level 5 dur = %d, want 300", got)
	}
	g.level = 100 // should clamp to the floor
	if got := g.dur(360, 15, 150); got != 150 {
		t.Fatalf("floored dur = %d, want 150", got)
	}
}

func TestDurUpScaling(t *testing.T) {
	// Detriment durations start short and grow toward a cap as the level climbs.
	g := &Game{level: 1}
	if got := g.durUp(240, 18, 480); got != 240 {
		t.Fatalf("level 1 durUp = %d, want 240", got)
	}
	g.level = 5
	if got := g.durUp(240, 18, 480); got != 312 {
		t.Fatalf("level 5 durUp = %d, want 312", got)
	}
	g.level = 100 // should clamp to the cap
	if got := g.durUp(240, 18, 480); got != 480 {
		t.Fatalf("capped durUp = %d, want 480", got)
	}
}

func TestAutoPilotAvoidsDeath(t *testing.T) {
	// Snake hugging the right wall heading right; the egg is up. The auto-pilot
	// must not steer into the wall (which would be instant death).
	g := &Game{
		gridW: 6, gridH: 6,
		dir:     dirRight,
		nextDir: dirRight,
		snake:   []point{{5, 3}, {4, 3}, {3, 3}},
		eggs:    []point{{5, 0}},
	}
	g.autoPilot()
	head := g.snake[0]
	np := head.add(g.nextDir)
	if !g.safeCell(np) {
		t.Fatalf("auto-pilot chose an unsafe move into %+v", np)
	}
}

func TestAirstrikeClearsAndStuns(t *testing.T) {
	g := &Game{gridW: 20, gridH: 10, level: airEggLevel, dir: dirRight}
	// A rightward trail; anchor ~3s ago lands at {9,5}.
	for i := 0; i < airDelay+10; i++ {
		g.trail = append(g.trail, point{i % 20, 5})
	}
	g.snake = []point{{19, 0}} // far from the strike - must survive
	g.walls = []point{{7, 5}, {2, 2}}
	g.mongoose = point{10, 4}
	g.mongooseAlive = true
	g.weapon = weaponAir
	g.weaponTimer = 100

	g.callAirstrike()

	if contains(g.walls, point{7, 5}) {
		t.Fatal("a wall on the strike path should be cleared")
	}
	if !contains(g.walls, point{2, 2}) {
		t.Fatal("a wall off the path should survive")
	}
	if g.mongooseStun == 0 {
		t.Fatal("the mongoose in the blast should be stunned")
	}
	if !contains(g.snake, point{19, 0}) {
		t.Fatal("the snake must never be hit by its own airstrike")
	}
	if g.weapon != weaponNone || g.weaponTimer != 0 {
		t.Fatalf("the airstrike should be consumed, got weapon=%d timer=%d", g.weapon, g.weaponTimer)
	}
	if g.jetTimer == 0 {
		t.Fatal("the jet fly-over animation should start")
	}
}

func TestFrenzyPhasesWalls(t *testing.T) {
	g := &Game{
		gridW: 10, gridH: 10,
		dir: dirRight, nextDir: dirRight,
		snake:       []point{{4, 5}, {3, 5}, {2, 5}},
		walls:       []point{{5, 5}}, // directly ahead
		frenzyTimer: 100,
	}
	g.step()
	if g.state == stateDead {
		t.Fatal("a frenzied snake should not die hitting a wall")
	}
	if g.snake[0] != (point{5, 5}) {
		t.Fatalf("frenzied snake should phase onto the wall cell, got %+v", g.snake[0])
	}
}

func TestFrenzyWrapsAtEdge(t *testing.T) {
	g := &Game{
		gridW: 10, gridH: 10,
		dir: dirRight, nextDir: dirRight,
		snake:       []point{{9, 5}, {8, 5}, {7, 5}}, // head at the right edge
		frenzyTimer: 100,
	}
	g.step()
	if g.state == stateDead {
		t.Fatal("a frenzied snake should wrap, not die, at the arena edge")
	}
	if g.snake[0] != (point{0, 5}) {
		t.Fatalf("frenzied snake should wrap to x=0, got %+v", g.snake[0])
	}
}

func TestPoisonStillDiesOnWall(t *testing.T) {
	// Poison only repels the mongoose - walls are still deadly.
	g := &Game{
		gridW: 10, gridH: 10,
		dir: dirRight, nextDir: dirRight,
		snake:           []point{{4, 5}, {3, 5}, {2, 5}},
		walls:           []point{{5, 5}},
		invincibleTimer: 100,
	}
	g.step()
	if g.state != stateDead {
		t.Fatal("a poisoned snake should still die when it hits a wall")
	}
}

func TestBulletLeavesArena(t *testing.T) {
	g := &Game{
		gridW: 6, gridH: 6,
		bullets: []bullet{{pos: point{5, 3}, dir: dirRight}}, // next step exits
	}
	g.updateBullets()
	if len(g.bullets) != 0 {
		t.Fatalf("bullet leaving the arena should be removed, got %d", len(g.bullets))
	}
}
