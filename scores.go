// scores.go - persistent high-score storage backed by a real SQLite database.
//
// The database file (scores.db) is written right next to the game in the
// current directory, so it's easy to find. We use modernc.org/sqlite, a
// pure-Go SQLite driver, so there's no C toolchain dependency.
package main

import (
	"database/sql"

	_ "modernc.org/sqlite"
)

// dbFile is the SQLite database filename, kept in the working directory.
const dbFile = "scores.db"

// leaderboardN is how many runs the leaderboard holds and displays.
const leaderboardN = 8

// ScoreRow is a single recorded run.
type ScoreRow struct {
	Initials string
	Score    int
	Level    int
}

// ScoreStore wraps the database. A nil *ScoreStore is safe to call - every
// method degrades gracefully, so the game still runs if the DB can't open.
type ScoreStore struct {
	db *sql.DB
}

// OpenScores opens (creating if needed) the high-score database.
func OpenScores() (*ScoreStore, error) {
	db, err := sql.Open("sqlite", dbFile)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS scores (
		id        INTEGER PRIMARY KEY AUTOINCREMENT,
		score     INTEGER NOT NULL,
		level     INTEGER NOT NULL,
		initials  TEXT NOT NULL DEFAULT '---',
		played_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`)
	if err != nil {
		db.Close()
		return nil, err
	}
	// Migrate databases created before initials existed. The error when the
	// column is already present is expected and ignored.
	db.Exec(`ALTER TABLE scores ADD COLUMN initials TEXT NOT NULL DEFAULT '---'`)
	return &ScoreStore{db: db}, nil
}

// Save records a finished run. No-op on a nil store or DB error.
func (s *ScoreStore) Save(initials string, score, level int) {
	if s == nil || s.db == nil {
		return
	}
	s.db.Exec(`INSERT INTO scores (initials, score, level) VALUES (?, ?, ?)`, initials, score, level)
}

// Clear erases every recorded score. No-op on a nil store or DB error.
func (s *ScoreStore) Clear() {
	if s == nil || s.db == nil {
		return
	}
	s.db.Exec(`DELETE FROM scores`)
}

// Best returns the highest score ever recorded (0 if none).
func (s *ScoreStore) Best() int {
	if s == nil || s.db == nil {
		return 0
	}
	var best sql.NullInt64
	s.db.QueryRow(`SELECT MAX(score) FROM scores`).Scan(&best)
	if best.Valid {
		return int(best.Int64)
	}
	return 0
}

// Qualifies reports whether a score earns a spot on the leaderboard (and thus
// the chance to enter initials).
func (s *ScoreStore) Qualifies(score int) bool {
	if s == nil || s.db == nil || score <= 0 {
		return false
	}
	rows := s.Top(leaderboardN)
	if len(rows) < leaderboardN {
		return true
	}
	return score > rows[len(rows)-1].Score
}

// Top returns the n highest runs, best first.
func (s *ScoreStore) Top(n int) []ScoreRow {
	if s == nil || s.db == nil {
		return nil
	}
	rows, err := s.db.Query(
		`SELECT initials, score, level FROM scores ORDER BY score DESC, played_at DESC LIMIT ?`, n)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []ScoreRow
	for rows.Next() {
		var r ScoreRow
		if err := rows.Scan(&r.Initials, &r.Score, &r.Level); err == nil {
			out = append(out, r)
		}
	}
	return out
}
