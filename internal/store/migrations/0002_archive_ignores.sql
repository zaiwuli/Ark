-- Archives whose pipeline the user deleted/cleared; scans must not re-adopt them.
CREATE TABLE IF NOT EXISTS archive_ignores (
	identity TEXT PRIMARY KEY,
	name TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
