-- +goose Up
ALTER TABLE activities
  ADD COLUMN IF NOT EXISTS allow_submissions boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS judging_criteria text NOT NULL DEFAULT '';

CREATE TABLE activity_submissions (
  id text PRIMARY KEY,
  activity_id text NOT NULL REFERENCES activities(id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  user_name text NOT NULL DEFAULT '',
  publication_id text NOT NULL,
  work_id text NOT NULL,
  title text NOT NULL,
  cover_url text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
  note text NOT NULL DEFAULT '',
  average_score numeric(5,1) NOT NULL DEFAULT 0 CHECK (average_score >= 0 AND average_score <= 100),
  judge_count integer NOT NULL DEFAULT 0 CHECK (judge_count >= 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (activity_id, user_id)
);
CREATE INDEX activity_submissions_activity_idx ON activity_submissions (activity_id, status, average_score DESC);

CREATE TABLE activity_judge_scores (
  submission_id text NOT NULL REFERENCES activity_submissions(id) ON DELETE CASCADE,
  judge_id text NOT NULL,
  judge_name text NOT NULL DEFAULT '',
  score integer NOT NULL CHECK (score BETWEEN 0 AND 100),
  comment text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (submission_id, judge_id)
);

-- +goose Down
DROP TABLE IF EXISTS activity_judge_scores;
DROP TABLE IF EXISTS activity_submissions;
ALTER TABLE activities
  DROP COLUMN IF EXISTS judging_criteria,
  DROP COLUMN IF EXISTS allow_submissions;
