package store

var schemaV1 = []string{
	`CREATE TABLE users (
		id TEXT PRIMARY KEY,
		username TEXT NOT NULL COLLATE NOCASE UNIQUE,
		display_name TEXT NOT NULL,
		password_hash TEXT NOT NULL,
		is_admin INTEGER NOT NULL DEFAULT 0,
		disabled INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE sessions (
		token_hash TEXT PRIMARY KEY,
		user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		expires_at TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX idx_sessions_user ON sessions(user_id)`,
	`CREATE TABLE settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE TABLE sync_state (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		boards_revision INTEGER NOT NULL
	)`,
	`CREATE TABLE boards (
		id TEXT PRIMARY KEY,
		title TEXT NOT NULL,
		visibility TEXT NOT NULL DEFAULT 'shop',
		archived INTEGER NOT NULL DEFAULT 0,
		position INTEGER NOT NULL,
		revision INTEGER NOT NULL DEFAULT 1,
		created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE board_members (
		board_id TEXT NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
		user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		role TEXT NOT NULL,
		PRIMARY KEY (board_id, user_id)
	)`,
	`CREATE INDEX idx_board_members_user ON board_members(user_id)`,
	`CREATE TABLE lists (
		id TEXT PRIMARY KEY,
		board_id TEXT NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
		title TEXT NOT NULL,
		position INTEGER NOT NULL,
		archived INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX idx_lists_board ON lists(board_id, position)`,
	`CREATE TABLE cards (
		id TEXT PRIMARY KEY,
		board_id TEXT NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
		list_id TEXT NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
		title TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		due_at TEXT,
		position INTEGER NOT NULL,
		archived INTEGER NOT NULL DEFAULT 0,
		created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE INDEX idx_cards_list ON cards(list_id, archived, position)`,
	`CREATE INDEX idx_cards_board ON cards(board_id)`,
	`CREATE TABLE labels (
		id TEXT PRIMARY KEY,
		board_id TEXT NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
		name TEXT NOT NULL DEFAULT '',
		color TEXT NOT NULL
	)`,
	`CREATE INDEX idx_labels_board ON labels(board_id)`,
	`CREATE TABLE card_labels (
		card_id TEXT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
		label_id TEXT NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
		PRIMARY KEY (card_id, label_id)
	)`,
	`CREATE TABLE card_members (
		card_id TEXT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
		user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		PRIMARY KEY (card_id, user_id)
	)`,
	`CREATE TABLE checklists (
		id TEXT PRIMARY KEY,
		card_id TEXT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
		title TEXT NOT NULL,
		position INTEGER NOT NULL
	)`,
	`CREATE INDEX idx_checklists_card ON checklists(card_id, position)`,
	`CREATE TABLE checklist_items (
		id TEXT PRIMARY KEY,
		checklist_id TEXT NOT NULL REFERENCES checklists(id) ON DELETE CASCADE,
		title TEXT NOT NULL,
		done INTEGER NOT NULL DEFAULT 0,
		position INTEGER NOT NULL
	)`,
	`CREATE INDEX idx_items_list ON checklist_items(checklist_id, position)`,
	`CREATE TABLE comments (
		id TEXT PRIMARY KEY,
		card_id TEXT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
		user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
		body TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX idx_comments_card ON comments(card_id, created_at)`,
	`CREATE TABLE attachments (
		id TEXT PRIMARY KEY,
		card_id TEXT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
		filename TEXT NOT NULL,
		mime TEXT NOT NULL,
		size INTEGER NOT NULL,
		created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX idx_attachments_card ON attachments(card_id)`,
	`INSERT INTO settings (key, value) VALUES ('registration_open', '1')`,
	`INSERT INTO sync_state (id, boards_revision) VALUES (1, 1)`,
}

var defaultLabels = []struct{ Name, Color string }{
	{"Rush", "red"},
	{"Hold", "orange"},
	{"Material", "amber"},
	{"Program", "indigo"},
	{"Inspect", "sky"},
	{"Ship", "green"},
}

var shopLists = []string{"Incoming", "Programming", "Setup", "On machine", "Inspection", "Ready"}

var labelColors = map[string]bool{
	"red": true, "orange": true, "amber": true, "yellow": true, "lime": true,
	"green": true, "teal": true, "sky": true, "blue": true, "indigo": true,
	"purple": true, "pink": true, "slate": true,
}
