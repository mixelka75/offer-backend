CREATE TABLE IF NOT EXISTS vacancies (
 id text PRIMARY KEY,
 source text NOT NULL,
 external_id text NOT NULL,
 direction text NOT NULL,
 title text NOT NULL,
 company text NOT NULL,
 description text NOT NULL,
 requirements jsonb NOT NULL DEFAULT '[]'::jsonb,
 education text NOT NULL,
 experience text NOT NULL,
 experience_years integer NOT NULL,
 format text NOT NULL,
 salary text NOT NULL,
 salary_min integer NOT NULL,
 salary_max integer NOT NULL,
 region_code text NOT NULL,
 region_name text NOT NULL,
 location text NOT NULL,
 url text NOT NULL,
 published_at timestamptz NOT NULL,
 modified_at timestamptz NOT NULL,
 synced_at timestamptz NOT NULL,
 UNIQUE (source, external_id)
);
CREATE INDEX IF NOT EXISTS vacancies_direction_modified ON vacancies(direction, modified_at DESC, id);
CREATE INDEX IF NOT EXISTS vacancies_region_modified ON vacancies(region_code, modified_at DESC, id);
CREATE INDEX IF NOT EXISTS vacancies_synced ON vacancies(synced_at);
