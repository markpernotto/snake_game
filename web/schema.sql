-- D1 (SQLite) schema for the global leaderboard.
-- Apply with:  wrangler d1 execute snake-scores --remote --file=web/schema.sql
CREATE TABLE IF NOT EXISTS scores (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  initials   TEXT    NOT NULL DEFAULT '---',
  score      INTEGER NOT NULL,
  level      INTEGER NOT NULL,
  created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_scores_score ON scores (score DESC);
