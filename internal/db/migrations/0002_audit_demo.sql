-- +goose Up
-- Demo visitors write audit rows too. They are marked so that the daily
-- maintenance can delete old ones; real rows are kept for good.
ALTER TABLE audit_log ADD COLUMN is_demo boolean NOT NULL DEFAULT false;
CREATE INDEX audit_log_demo_at_idx ON audit_log (at) WHERE is_demo;

-- +goose Down
DROP INDEX audit_log_demo_at_idx;
ALTER TABLE audit_log DROP COLUMN is_demo;
