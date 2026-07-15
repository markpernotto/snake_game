// scores_common.go - types shared by both score-store backends (the desktop
// SQLite store in scores.go and the web/D1 store in scores_js.go).
package main

// leaderboardN is how many runs the leaderboard holds and displays.
const leaderboardN = 8

// ScoreRow is a single recorded run. The json tags match the leaderboard API
// (lowercase keys), so the web build can unmarshal /api/scores directly.
type ScoreRow struct {
	Initials string `json:"initials"`
	Score    int    `json:"score"`
	Level    int    `json:"level"`
}
