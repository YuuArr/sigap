-- +goose Up
-- An enrollment token enrolls one PC. used_at marks it spent, used_device_id
-- says which PC it enrolled, and created_at lets admins list their tokens.
ALTER TABLE enroll_tokens
    ADD COLUMN created_at     timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN used_at        timestamptz,
    ADD COLUMN used_device_id bigint REFERENCES devices (id) ON DELETE SET NULL;

-- Tokens made before this migration: their creation time is in the audit log.
UPDATE enroll_tokens t SET created_at = a.at
FROM (SELECT substr(target, 14)::bigint AS id, min(at) AS at
      FROM audit_log
      WHERE action = 'enroll_token.create' AND target ~ '^enroll_token:[0-9]+$'
      GROUP BY 1) a
WHERE t.id = a.id;

-- A token that already enrolled a PC is spent, so a leaked copy is useless.
UPDATE enroll_tokens t SET used_at = a.at, used_device_id = d.id
FROM (SELECT DISTINCT ON ((data ->> 'tokenId')::bigint)
             (data ->> 'tokenId')::bigint AS token_id,
             substr(target, 8)::bigint AS device_id,
             at
      FROM audit_log
      WHERE action = 'agent.enroll' AND data ->> 'tokenId' ~ '^[0-9]+$' AND target ~ '^device:[0-9]+$'
      ORDER BY (data ->> 'tokenId')::bigint, at) a
LEFT JOIN devices d ON d.id = a.device_id
WHERE t.id = a.token_id;

-- +goose Down
ALTER TABLE enroll_tokens
    DROP COLUMN used_device_id,
    DROP COLUMN used_at,
    DROP COLUMN created_at;
