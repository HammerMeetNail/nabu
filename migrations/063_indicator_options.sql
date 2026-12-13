-- Per-type settings for an activity's types (indicator labels), keyed by
-- label: {"🤱 breast": {"hidden": true}, "🥣 solids": {"unit": "bites"},
-- "🍪 snack": {"noAmount": true}}. A hidden type is left off new logs but
-- stays on the logs that used it. A type with its own unit records its amount
-- in chore_logs.indicator_amounts, never in indicator_volumes, so every
-- volume total keeps adding one unit.
ALTER TABLE chores ADD COLUMN IF NOT EXISTS indicator_options JSONB NOT NULL DEFAULT '{}'::jsonb;

-- A type's amount in that type's own unit: {"🥣 solids": {"amount": 3,
-- "unit": "bites"}}. Amounts in the log's unit stay in indicator_volumes.
ALTER TABLE chore_logs ADD COLUMN IF NOT EXISTS indicator_amounts JSONB;
