CREATE TABLE users (
    id             INTEGER PRIMARY KEY,
    username       TEXT    NOT NULL,
    username_folded TEXT   NOT NULL,
    password_hash  TEXT    NOT NULL,
    email          TEXT,
    email_folded   TEXT,
    totp_secret    TEXT,
    avatar         TEXT,
    bio            TEXT,
    theme_settings TEXT    NOT NULL DEFAULT '{}',
    is_admin       INTEGER NOT NULL DEFAULT 0,
    created_at     INTEGER NOT NULL,
    last_login_at  INTEGER NOT NULL DEFAULT 0,
    totp_step      INTEGER NOT NULL DEFAULT 0,
    deactivated_at INTEGER
) STRICT;

CREATE UNIQUE INDEX users_username_folded ON users (username_folded);
CREATE UNIQUE INDEX users_email_folded ON users (email_folded) WHERE email_folded IS NOT NULL;

CREATE TABLE recovery_codes (
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash TEXT    NOT NULL,
    PRIMARY KEY (user_id, code_hash)
) STRICT, WITHOUT ROWID;

CREATE TABLE sessions (
    id           INTEGER PRIMARY KEY,
    token_hash   TEXT    NOT NULL,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX sessions_token_hash ON sessions (token_hash);
CREATE INDEX sessions_user ON sessions (user_id);

CREATE TABLE agent_tokens (
    id           INTEGER PRIMARY KEY,
    token_hash   TEXT    NOT NULL,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER,
    revoked_at   INTEGER
) STRICT;

CREATE UNIQUE INDEX agent_tokens_token_hash ON agent_tokens (token_hash);
CREATE INDEX agent_tokens_user ON agent_tokens (user_id);

CREATE TABLE one_time_links (
    id         INTEGER PRIMARY KEY,
    token_hash TEXT    NOT NULL,
    kind       TEXT    NOT NULL CHECK (kind IN ('invite', 'reset')),
    user_id    INTEGER REFERENCES users (id) ON DELETE CASCADE,
    created_by INTEGER NOT NULL REFERENCES users (id),
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    used_at    INTEGER
) STRICT;

CREATE UNIQUE INDEX one_time_links_token_hash ON one_time_links (token_hash);

CREATE TABLE rate_limits (
    bucket       TEXT    NOT NULL PRIMARY KEY,
    window_start INTEGER NOT NULL,
    count        INTEGER NOT NULL
) STRICT;

CREATE TABLE teams (
    id               INTEGER PRIMARY KEY,
    name             TEXT    NOT NULL,
    name_folded      TEXT    NOT NULL,
    short_code       TEXT    NOT NULL,
    short_code_folded TEXT   NOT NULL,
    next_number      INTEGER NOT NULL DEFAULT 1,
    avatar           TEXT,
    description      TEXT,
    archived_at      INTEGER,
    created_at       INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX teams_short_code_folded ON teams (short_code_folded);
CREATE UNIQUE INDEX teams_name_folded ON teams (name_folded);

CREATE TABLE team_members (
    team_id INTEGER NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role    TEXT    NOT NULL CHECK (role IN ('admin', 'member')),
    added_at INTEGER NOT NULL,
    PRIMARY KEY (team_id, user_id)
) STRICT;

CREATE INDEX team_members_user ON team_members (user_id);

CREATE TABLE work_states (
    id          INTEGER PRIMARY KEY,
    team_id     INTEGER NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    name_folded TEXT    NOT NULL,
    role        TEXT    CHECK (role IN ('default', 'accepted', 'rejected', 'final')),
    position    INTEGER NOT NULL,
    created_at  INTEGER NOT NULL,
    rank_epoch  INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE UNIQUE INDEX work_states_team_role ON work_states (team_id, role) WHERE role IS NOT NULL;
CREATE UNIQUE INDEX work_states_team_name ON work_states (team_id, name_folded);
CREATE INDEX work_states_team_position ON work_states (team_id, position);

CREATE TABLE items (
    id             INTEGER PRIMARY KEY,
    kind           TEXT    NOT NULL CHECK (kind IN ('ticket', 'bucket')),
    origin_team_id INTEGER NOT NULL REFERENCES teams (id),
    number         INTEGER NOT NULL,
    team_id        INTEGER NOT NULL REFERENCES teams (id),
    title          TEXT    NOT NULL,
    description    TEXT    NOT NULL DEFAULT '',
    reporter_id    INTEGER NOT NULL REFERENCES users (id),
    assignee_id    INTEGER REFERENCES users (id),
    priority       INTEGER NOT NULL DEFAULT 3 CHECK (priority BETWEEN 1 AND 4),
    icon           TEXT,
    color          TEXT,
    bucket_id      INTEGER REFERENCES items (id),
    state_id       INTEGER NOT NULL REFERENCES work_states (id),
    planned_end    TEXT,
    actual_start   INTEGER,
    actual_end     INTEGER,
    reject_reason  TEXT CHECK (reject_reason IN ('cancelled', 'duplicate')),
    reject_note    TEXT,
    rank           TEXT    NOT NULL COLLATE BINARY,
    version        INTEGER NOT NULL DEFAULT 1,
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL,
    CHECK (kind = 'bucket' OR icon IS NULL),
    CHECK (kind = 'ticket' OR bucket_id IS NULL)
) STRICT;

CREATE UNIQUE INDEX items_identifier ON items (origin_team_id, number);
CREATE UNIQUE INDEX items_state_rank ON items (state_id, rank);
CREATE INDEX items_team_state ON items (team_id, state_id);
CREATE INDEX items_bucket ON items (bucket_id) WHERE bucket_id IS NOT NULL;
CREATE INDEX items_assignee ON items (assignee_id) WHERE assignee_id IS NOT NULL;
CREATE INDEX items_reporter ON items (reporter_id);
CREATE INDEX items_kind ON items (kind);
CREATE INDEX items_created ON items (created_at);
CREATE INDEX items_started ON items (actual_start) WHERE actual_start IS NOT NULL;
CREATE INDEX items_completed ON items (actual_end) WHERE actual_end IS NOT NULL;
CREATE INDEX items_due ON items (planned_end) WHERE planned_end IS NOT NULL;

CREATE TABLE labels (
    id          INTEGER PRIMARY KEY,
    name        TEXT    NOT NULL,
    name_folded TEXT    NOT NULL,
    created_at  INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX labels_name_folded ON labels (name_folded);

CREATE TABLE item_labels (
    item_id  INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    label_id INTEGER NOT NULL REFERENCES labels (id) ON DELETE CASCADE,
    PRIMARY KEY (item_id, label_id)
) STRICT;

CREATE INDEX item_labels_label ON item_labels (label_id);

CREATE TABLE relations (
    id           INTEGER PRIMARY KEY,
    from_item_id INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    to_item_id   INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    kind         TEXT    NOT NULL
                 CHECK (kind IN ('blocks', 'follows_up', 'duplicates', 'relates_to')),
    created_by   INTEGER NOT NULL REFERENCES users (id),
    created_at   INTEGER NOT NULL,
    CHECK (from_item_id <> to_item_id)
) STRICT;

CREATE UNIQUE INDEX relations_edge ON relations (from_item_id, to_item_id, kind);
CREATE INDEX relations_to ON relations (to_item_id);

CREATE TABLE comments (
    id         INTEGER PRIMARY KEY,
    item_id    INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    author_id  INTEGER NOT NULL REFERENCES users (id),
    body       TEXT    NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
) STRICT;

CREATE INDEX comments_item ON comments (item_id, id);

CREATE TABLE appearance (
    id             INTEGER PRIMARY KEY CHECK (id = 1),
    colour_mode    TEXT    NOT NULL CHECK (colour_mode IN ('palette', 'hex', 'off')),
    hidden_groups  TEXT    NOT NULL,
    hidden_colours TEXT    NOT NULL,
    theme_settings TEXT    NOT NULL DEFAULT '{}',
    title          TEXT    NOT NULL DEFAULT '',
    icon_type      TEXT    NOT NULL DEFAULT '',
    icon           BLOB,
    icon_at        INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE instance_settings (
    id                INTEGER PRIMARY KEY CHECK (id = 1),
    automatic_updates INTEGER NOT NULL CHECK (automatic_updates IN (0, 1))
) STRICT;

CREATE TABLE icon_sets (
    id          INTEGER PRIMARY KEY,
    name        TEXT    NOT NULL,
    prefix      TEXT    NOT NULL UNIQUE,
    hidden      INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1)),
    uploader_id INTEGER NOT NULL REFERENCES users (id),
    created_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE icons (
    set_id   INTEGER NOT NULL REFERENCES icon_sets (id) ON DELETE CASCADE,
    name     TEXT    NOT NULL,
    view_box TEXT    NOT NULL,
    body     TEXT    NOT NULL,
    PRIMARY KEY (set_id, name)
) STRICT;

CREATE TABLE media (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id      INTEGER REFERENCES items (id) ON DELETE SET NULL,
    uploader_id  INTEGER NOT NULL REFERENCES users (id),
    filename     TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size         INTEGER NOT NULL CHECK (size >= 0),
    digest       TEXT,
    status       TEXT NOT NULL CHECK (status IN ('pending', 'ready', 'deleted', 'missing')),
    legacy       INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL,
    attempt      INTEGER NOT NULL DEFAULT 0,
    touched      INTEGER NOT NULL DEFAULT 0,
    owner        TEXT COLLATE NOCASE,
    request_key  TEXT,
    UNIQUE (item_id, filename),
    CHECK (status != 'ready' OR (digest IS NOT NULL AND length(digest) = 64))
) STRICT;

CREATE UNIQUE INDEX media_address ON media (owner, filename);
CREATE UNIQUE INDEX media_request ON media (item_id, uploader_id, request_key);

CREATE TABLE media_chunks (
    media_id INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    part     INTEGER NOT NULL CHECK (part >= 0),
    data     BLOB NOT NULL CHECK (length(data) BETWEEN 1 AND 262144),
    PRIMARY KEY (media_id, part)
) STRICT, WITHOUT ROWID;

CREATE TABLE legacy_media_items (
    item_id  INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    media_id INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    PRIMARY KEY (item_id, media_id)
) STRICT;

CREATE TABLE media_refs (
    item_id    INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    comment_id INTEGER NOT NULL,
    media_id   INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    PRIMARY KEY (item_id, comment_id, media_id)
) STRICT;
CREATE INDEX media_refs_file ON media_refs (media_id);
CREATE INDEX media_pending ON media (touched) WHERE status = 'pending';

CREATE TABLE forges (
    id             INTEGER PRIMARY KEY,
    kind           TEXT    NOT NULL CHECK (kind IN ('github', 'forgejo', 'gitlab')),
    mode           TEXT    NOT NULL CHECK (mode IN ('poll', 'webhook')),
    url            TEXT    NOT NULL,
    account        TEXT    NOT NULL,
    token          TEXT    NOT NULL,
    webhook_secret TEXT    NOT NULL,
    poll_minutes   INTEGER NOT NULL CHECK (poll_minutes BETWEEN 1 AND 1440),
    created_by     INTEGER NOT NULL REFERENCES users (id),
    created_at     INTEGER NOT NULL,
    synced_at      INTEGER,
    sync_error     TEXT
) STRICT;

CREATE TABLE forge_repos (
    forge_id    INTEGER NOT NULL REFERENCES forges (id) ON DELETE CASCADE,
    repo        TEXT    NOT NULL,
    read_to     INTEGER NOT NULL,
    etag        TEXT    NOT NULL,
    all_read_at INTEGER NOT NULL,
    denied_at   INTEGER NOT NULL,
    PRIMARY KEY (forge_id, repo)
) STRICT, WITHOUT ROWID;

CREATE TABLE pull_requests (
    id         INTEGER PRIMARY KEY,
    remote     TEXT    NOT NULL UNIQUE,
    repo       TEXT    NOT NULL,
    number     INTEGER NOT NULL,
    title      TEXT    NOT NULL,
    url        TEXT    NOT NULL,
    state      TEXT    NOT NULL CHECK (state IN ('open', 'draft', 'merged', 'closed')),
    author     TEXT    NOT NULL,
    updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE item_pull_requests (
    item_id         INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    pull_request_id INTEGER NOT NULL REFERENCES pull_requests (id) ON DELETE CASCADE,
    PRIMARY KEY (item_id, pull_request_id)
) STRICT;

CREATE INDEX item_pull_requests_pull_request ON item_pull_requests (pull_request_id);

CREATE TABLE manual_pull_requests (
    id         INTEGER PRIMARY KEY,
    item_id    INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    url        TEXT    NOT NULL,
    repo       TEXT    NOT NULL,
    number     INTEGER NOT NULL,
    title      TEXT    NOT NULL,
    state      TEXT    NOT NULL CHECK (state IN ('unknown', 'open', 'draft', 'merged', 'closed')),
    author     TEXT    NOT NULL,
    updated_at INTEGER NOT NULL,
    checked_at INTEGER NOT NULL,
    UNIQUE (item_id, url)
) STRICT;

CREATE INDEX manual_pull_requests_checked ON manual_pull_requests (checked_at);

CREATE TABLE saved_views (
    id          INTEGER PRIMARY KEY,
    team_id     INTEGER NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    name_folded TEXT    NOT NULL,
    query       TEXT    NOT NULL DEFAULT '',
    pin_board   INTEGER NOT NULL DEFAULT 0,
    pin_backlog INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX saved_views_team_name ON saved_views (team_id, name_folded);

CREATE TABLE saved_view_refs (
    id         INTEGER PRIMARY KEY,
    view_id    INTEGER NOT NULL REFERENCES saved_views (id) ON DELETE CASCADE,
    dimension  TEXT    NOT NULL
               CHECK (dimension IN ('state', 'label', 'assignee', 'reporter', 'bucket', 'team')),
    ref_id     INTEGER
) STRICT;

CREATE INDEX saved_view_refs_view ON saved_view_refs (view_id);
CREATE INDEX saved_view_refs_ref ON saved_view_refs (dimension, ref_id);

CREATE TABLE events (
    seq            INTEGER PRIMARY KEY AUTOINCREMENT,
    at             INTEGER NOT NULL,
    actor_id       INTEGER REFERENCES users (id),
    agent_token_id INTEGER REFERENCES agent_tokens (id),
    kind           TEXT    NOT NULL,
    entity         TEXT    NOT NULL
                   CHECK (entity IN ('item', 'comment', 'team', 'user',
                                     'saved_view', 'work_state', 'instance')),
    entity_id      INTEGER,
    item_id        INTEGER,
    team_id        INTEGER,
    field          TEXT,
    old_value      TEXT,
    new_value      TEXT
) STRICT;

CREATE INDEX events_item ON events (item_id, seq) WHERE item_id IS NOT NULL;
CREATE INDEX events_team ON events (team_id, seq) WHERE team_id IS NOT NULL;
CREATE INDEX events_actor ON events (actor_id, seq);
CREATE INDEX events_agent ON events (agent_token_id, seq) WHERE agent_token_id IS NOT NULL;
