CREATE TABLE IF NOT EXISTS users (
 id text PRIMARY KEY, login text NOT NULL UNIQUE, password text NOT NULL,
 state jsonb NOT NULL, revision integer NOT NULL DEFAULT 0, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS sessions (
 token_hash text PRIMARY KEY, user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 expires_at timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS ai_requests (
 user_id text REFERENCES users(id) ON DELETE SET NULL,
 request_key text NOT NULL, request_hash text NOT NULL, kind text NOT NULL,
 status text NOT NULL, cost numeric(16,9) NOT NULL DEFAULT 0,
 result jsonb, created_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz,
 PRIMARY KEY(request_key)
);
CREATE INDEX IF NOT EXISTS ai_user_time ON ai_requests(user_id,created_at);
CREATE TABLE IF NOT EXISTS auth_attempts (
 bucket text PRIMARY KEY, hits integer NOT NULL, window_start timestamptz NOT NULL
);
