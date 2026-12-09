// Package realmsmail maintains in-game notices and their optional BBS copies.
package realmsmail

// Migration adds one account choice per installation, a private notice stream,
// and its separately retried board deliveries. The world writer applies it.
const Migration = `
	CREATE TABLE realm_mail_accounts (
		world_id TEXT NOT NULL REFERENCES world(id),
		owner_id TEXT NOT NULL,
		board_id TEXT NOT NULL,
		player_id INTEGER NOT NULL CHECK (player_id > 0),
		copy_to_bbs INTEGER NOT NULL CHECK (copy_to_bbs IN (0, 1)),
		first_entry_ns INTEGER NOT NULL,
		PRIMARY KEY (world_id, owner_id),
		UNIQUE (world_id, board_id, player_id)
	) STRICT;
	CREATE TABLE realm_mail_notices (
		number INTEGER PRIMARY KEY AUTOINCREMENT,
		world_id TEXT NOT NULL REFERENCES world(id),
		owner_id TEXT NOT NULL,
		ruler_id TEXT,
		event_id TEXT NOT NULL,
		kind TEXT NOT NULL CHECK (kind IN ('welcome','campaign','mission','invitation')),
		sender TEXT NOT NULL,
		subject TEXT NOT NULL,
		format TEXT NOT NULL CHECK (format IN ('plain','markdown-lite-v1')),
		body TEXT NOT NULL,
		received_ns INTEGER NOT NULL,
		read_ns INTEGER,
		UNIQUE (world_id, event_id),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id),
		CHECK ((kind = 'welcome') = (ruler_id IS NULL))
	) STRICT;
	CREATE INDEX realm_mail_owner_notices ON realm_mail_notices (world_id, owner_id, ruler_id, number DESC);
	CREATE TABLE realm_mail_outbox (
		number INTEGER PRIMARY KEY REFERENCES realm_mail_notices(number),
		state TEXT NOT NULL CHECK (state IN ('pending','sending','delivered','suppressed','failed')),
		attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
		next_attempt_ns INTEGER NOT NULL,
		last_problem TEXT NOT NULL DEFAULT '',
		suppress_retry INTEGER NOT NULL DEFAULT 0 CHECK (suppress_retry IN (0,1)),
		bbs_message_id INTEGER,
		CHECK ((state = 'delivered') = (bbs_message_id IS NOT NULL)),
		CHECK (bbs_message_id IS NULL OR bbs_message_id > 0)
	) STRICT;
	CREATE INDEX realm_mail_due ON realm_mail_outbox (state, next_attempt_ns, number);
	CREATE TABLE realm_mail_rollover (
		world_id TEXT NOT NULL REFERENCES world(id),
		ruler_id TEXT NOT NULL,
		event_key TEXT NOT NULL,
		due_ns INTEGER NOT NULL,
		notice_json TEXT NOT NULL,
		published INTEGER NOT NULL DEFAULT 0 CHECK (published IN (0, 1)),
		PRIMARY KEY (world_id, ruler_id, event_key),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE INDEX realm_mail_rollover_due ON realm_mail_rollover (world_id, due_ns) WHERE published = 0;
	CREATE TABLE realm_mail_delivery_health (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		binding_json TEXT NOT NULL,
		checked_ns INTEGER NOT NULL,
		last_ack_ns INTEGER
	) STRICT;`
