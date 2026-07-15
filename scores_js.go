//go:build js

// scores_js.go - WEB high-score storage for the WASM build. There is no local
// filesystem in the browser, so instead of SQLite this talks to the same-origin
// Cloudflare Pages Function at /api/scores, which is backed by a real SQLite
// database (Cloudflare D1).
//
// The game loop is synchronous but fetch() is async, so we keep an in-memory
// cache of the leaderboard: reads (Top/Best/Qualifies) return the cache, and it
// is refreshed in the background after Open and after every Save.
package main

import (
	"encoding/json"
	"strconv"
	"syscall/js"
)

const scoresAPI = "/api/scores"

// canResetScores is false on the web: no visitor may wipe the global leaderboard.
const canResetScores = false

// canQuit is false on the web: exiting would kill the WASM program and freeze
// the canvas. Browser players just close the tab.
const canQuit = false

// ScoreStore holds the cached leaderboard (best-first).
type ScoreStore struct {
	top []ScoreRow
}

// OpenScores returns a store and kicks off the first leaderboard fetch.
func OpenScores() (*ScoreStore, error) {
	s := &ScoreStore{}
	s.refresh()
	return s, nil
}

// refresh asynchronously reloads the top scores into the cache.
func (s *ScoreStore) refresh() {
	fetchText(scoresAPI+"?limit="+strconv.Itoa(leaderboardN), func(body string) {
		var rows []ScoreRow
		if err := json.Unmarshal([]byte(body), &rows); err == nil {
			s.top = rows
		}
	})
}

// Save posts a finished run to the leaderboard, then refreshes the cache.
func (s *ScoreStore) Save(initials string, score, level int) {
	if s == nil {
		return
	}
	body, _ := json.Marshal(map[string]any{
		"initials": initials,
		"score":    score,
		"level":    level,
	})
	postJSON(scoresAPI, string(body), func() { s.refresh() })
}

// Clear is intentionally a no-op on the web: no visitor should be able to wipe
// the shared global leaderboard.
func (s *ScoreStore) Clear() {}

// Best returns the top cached score (0 if the cache is empty).
func (s *ScoreStore) Best() int {
	if s == nil || len(s.top) == 0 {
		return 0
	}
	return s.top[0].Score
}

// Qualifies reports whether a score would make the leaderboard, per the cache.
func (s *ScoreStore) Qualifies(score int) bool {
	if s == nil || score <= 0 {
		return false
	}
	if len(s.top) < leaderboardN {
		return true
	}
	return score > s.top[len(s.top)-1].Score
}

// Top returns up to n cached rows, best first.
func (s *ScoreStore) Top(n int) []ScoreRow {
	if s == nil {
		return nil
	}
	if n > len(s.top) {
		n = len(s.top)
	}
	return s.top[:n]
}

// ---- tiny promise helpers over the browser fetch() API --------------------

// onceThen attaches a one-shot .then() callback to a JS promise and releases
// the Go function wrapper after it fires (avoiding a leak).
func onceThen(p js.Value, fn func(js.Value)) {
	var cb js.Func
	cb = js.FuncOf(func(this js.Value, args []js.Value) any {
		defer cb.Release()
		var v js.Value
		if len(args) > 0 {
			v = args[0]
		}
		fn(v)
		return nil
	})
	p.Call("then", cb)
}

// fetchText GETs a URL and hands the response body text to onOK. Failures are
// swallowed - the game just keeps showing whatever is cached.
func fetchText(url string, onOK func(string)) {
	onceThen(js.Global().Call("fetch", url), func(resp js.Value) {
		onceThen(resp.Call("text"), func(text js.Value) {
			onOK(text.String())
		})
	})
}

// postJSON POSTs a JSON body and calls onDone (if set) once the request settles.
func postJSON(url, body string, onDone func()) {
	opts := map[string]any{
		"method":  "POST",
		"headers": map[string]any{"Content-Type": "application/json"},
		"body":    body,
	}
	onceThen(js.Global().Call("fetch", url, js.ValueOf(opts)), func(js.Value) {
		if onDone != nil {
			onDone()
		}
	})
}
