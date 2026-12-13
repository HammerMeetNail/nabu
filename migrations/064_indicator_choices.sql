-- What was picked from a type's choices when logging it, by type:
-- {"🥣 solids": "banana"}. A type's choices live in its settings in
-- chores.indicator_options ({"choices": ["banana", "avocado"]}), which needs
-- no change.
ALTER TABLE chore_logs ADD COLUMN IF NOT EXISTS indicator_choices JSONB;
