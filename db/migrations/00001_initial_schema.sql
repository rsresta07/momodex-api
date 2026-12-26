-- +goose Up
CREATE TABLE users (
  id UUID PRIMARY KEY,
  google_id TEXT NOT NULL UNIQUE,
  email TEXT NOT NULL UNIQUE,
  username TEXT NOT NULL,
  avatar_url TEXT NOT NULL DEFAULT '',
  role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- official_* is copied from the newest review and audience_* is counted from ratings that still count.
CREATE TABLE momo_spots (
  id UUID PRIMARY KEY,
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  address TEXT NOT NULL,
  city TEXT NOT NULL,
  latitude DOUBLE PRECISION NOT NULL CHECK (latitude BETWEEN -90 AND 90),
  longitude DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
  price_range TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  specialty_type TEXT NOT NULL DEFAULT '',
  momo_types TEXT[] NOT NULL DEFAULT '{}',
  meat_types TEXT[] NOT NULL DEFAULT '{}',
  official_score NUMERIC(2,1) NOT NULL DEFAULT 0,
  official_achar NUMERIC(2,1) NOT NULL DEFAULT 0,
  official_size NUMERIC(2,1) NOT NULL DEFAULT 0,
  official_value NUMERIC(2,1) NOT NULL DEFAULT 0,
  official_notes TEXT NOT NULL DEFAULT '',
  audience_score NUMERIC(2,1) NOT NULL DEFAULT 0,
  total_audience_count INTEGER NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One row per visit of the critic.
CREATE TABLE reviews (
  id UUID PRIMARY KEY,
  spot_id UUID NOT NULL REFERENCES momo_spots(id) ON DELETE CASCADE,
  score NUMERIC(2,1) NOT NULL CHECK (score BETWEEN 0 AND 5),
  achar NUMERIC(2,1) NOT NULL CHECK (achar BETWEEN 1 AND 5),
  size NUMERIC(2,1) NOT NULL CHECK (size BETWEEN 1 AND 5),
  value NUMERIC(2,1) NOT NULL CHECK (value BETWEEN 1 AND 5),
  notes TEXT NOT NULL DEFAULT '',
  reason TEXT NOT NULL DEFAULT '',
  visited_on DATE NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX reviews_newest ON reviews (spot_id, visited_on DESC, created_at DESC);

-- Never edited. Rating again sets replaced_at on the person's earlier one, which then stops counting.
CREATE TABLE ratings (
  id UUID PRIMARY KEY,
  spot_id UUID NOT NULL REFERENCES momo_spots(id) ON DELETE CASCADE,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  score NUMERIC(2,1) NOT NULL CHECK (score BETWEEN 0 AND 5),
  comment TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  replaced_at TIMESTAMPTZ
);
CREATE INDEX ratings_newest ON ratings (spot_id, created_at DESC);
CREATE UNIQUE INDEX ratings_one_counts ON ratings (spot_id, user_id) WHERE replaced_at IS NULL;

-- +goose Down
DROP TABLE ratings;
DROP TABLE reviews;
DROP TABLE momo_spots;
DROP TABLE users;
