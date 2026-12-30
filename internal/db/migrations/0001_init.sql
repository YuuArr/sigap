-- +goose Up
CREATE TABLE users (
    id            bigserial PRIMARY KEY,
    email         text NOT NULL UNIQUE,
    name          text NOT NULL,
    password_hash text NOT NULL,
    role          text NOT NULL CHECK (role IN ('karyawan', 'teknisi', 'admin')),
    division      text NOT NULL DEFAULT '',
    is_demo       boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    csrf_token text NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

CREATE TABLE enroll_tokens (
    id         bigserial PRIMARY KEY,
    token_hash bytea NOT NULL UNIQUE,
    label      text NOT NULL,
    expires_at timestamptz NOT NULL,
    revoked    boolean NOT NULL DEFAULT false,
    created_by bigint REFERENCES users (id) ON DELETE SET NULL
);

CREATE TABLE devices (
    id             bigserial PRIMARY KEY,
    alias          text NOT NULL,
    hostname_alias text NOT NULL,
    division       text NOT NULL DEFAULT '',
    owner_user_id  bigint REFERENCES users (id) ON DELETE SET NULL,
    agent_key_hash bytea NOT NULL UNIQUE,
    is_simulated   boolean NOT NULL DEFAULT false,
    os_version     text NOT NULL DEFAULT '',
    ip_local       text NOT NULL DEFAULT '',
    last_seen_at   timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX devices_owner_user_id_idx ON devices (owner_user_id);

CREATE TABLE device_metrics (
    id            bigserial PRIMARY KEY,
    device_id     bigint NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    at            timestamptz NOT NULL DEFAULT now(),
    cpu_pct       double precision NOT NULL,
    ram_pct       double precision NOT NULL,
    ram_total_mb  integer NOT NULL,
    disks         jsonb NOT NULL DEFAULT '[]',
    uptime_s      bigint NOT NULL,
    startup_count integer NOT NULL,
    services      jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX device_metrics_device_at_idx ON device_metrics (device_id, at DESC);
CREATE INDEX device_metrics_at_idx ON device_metrics (at);

CREATE TABLE tickets (
    id           bigserial PRIMARY KEY,
    number       serial NOT NULL UNIQUE,
    title        text NOT NULL,
    body         text NOT NULL DEFAULT '',
    status       text NOT NULL DEFAULT 'baru' CHECK (status IN ('baru', 'dikerjakan', 'menunggu', 'selesai')),
    priority     text NOT NULL DEFAULT 'sedang' CHECK (priority IN ('rendah', 'sedang', 'tinggi', 'kritis')),
    category     text NOT NULL DEFAULT '',
    requester_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    assignee_id  bigint REFERENCES users (id) ON DELETE SET NULL,
    device_id    bigint REFERENCES devices (id) ON DELETE SET NULL,
    is_demo      boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    closed_at    timestamptz
);
CREATE INDEX tickets_requester_id_idx ON tickets (requester_id);
CREATE INDEX tickets_device_id_idx ON tickets (device_id);

CREATE TABLE ticket_comments (
    id         bigserial PRIMARY KEY,
    ticket_id  bigint NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    author_id  bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    body       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ticket_comments_ticket_id_idx ON ticket_comments (ticket_id);

CREATE TABLE ticket_events (
    id        bigserial PRIMARY KEY,
    ticket_id bigint NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    actor_id  bigint REFERENCES users (id) ON DELETE SET NULL,
    kind      text NOT NULL,
    data      jsonb NOT NULL DEFAULT '{}',
    at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ticket_events_ticket_id_idx ON ticket_events (ticket_id);

-- actor_id has no foreign key on purpose: the audit log must survive, unchanged,
-- the deletion of the users it mentions (the nightly demo reset).
CREATE TABLE audit_log (
    id       bigserial PRIMARY KEY,
    actor_id bigint,
    action   text NOT NULL,
    target   text NOT NULL,
    data     jsonb NOT NULL DEFAULT '{}',
    at       timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE audit_log, ticket_events, ticket_comments, tickets, device_metrics, devices, enroll_tokens, sessions, users;
