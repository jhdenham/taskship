-- Every task's permanent short ID (ADR-058), computed from its UUID. Two
-- tasks can share one, so the index isn't unique. migrate fills it in for
-- existing tasks, since computing it needs Go.
ALTER TABLE tasks ADD COLUMN short_id TEXT;
CREATE INDEX tasks_short_id ON tasks (short_id);
