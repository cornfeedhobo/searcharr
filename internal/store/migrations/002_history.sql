CREATE TABLE search_history (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 instance_id bigint NOT NULL REFERENCES instances ON DELETE CASCADE,
 instance_name text NOT NULL,
 skill text NOT NULL CHECK(skill IN ('search_missing','search_upgrades')),
 wanted_count integer NOT NULL DEFAULT 0 CHECK(wanted_count>=0),
 triggered_count integer NOT NULL DEFAULT 0 CHECK(triggered_count>=0),
 verified_count integer NOT NULL DEFAULT 0 CHECK(verified_count>=0),
 started_at timestamptz NOT NULL DEFAULT now(),
 finished_at timestamptz,
 status text NOT NULL DEFAULT 'running' CHECK(status IN ('running','error','pending','success','partial','failed','unverified')),
 error_message text
);
CREATE INDEX run_latest ON search_history(instance_id,skill,started_at DESC,id DESC);
CREATE INDEX history_page ON search_history(started_at DESC,id DESC);
CREATE TABLE search_history_items (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 run_id bigint NOT NULL REFERENCES search_history ON DELETE CASCADE,
 title text NOT NULL,
 arr_id bigint,
 item_type text NOT NULL CHECK(item_type IN ('movie','series','season','episode')),
 command_id bigint,
 command_status text NOT NULL CHECK(command_status IN ('submitted','completed','failed','expired','unknown','grabbed','no_hit')),
 cache_key text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 verified_at timestamptz,
 last_checked_at timestamptz,
 CHECK(command_status NOT IN ('submitted','completed') OR command_id IS NOT NULL),
 CHECK(command_status<>'unknown' OR (command_id IS NULL AND verified_at IS NULL AND last_checked_at IS NULL))
);
CREATE INDEX run_items ON search_history_items(run_id,id);
CREATE INDEX pending_items ON search_history_items(command_id,id) WHERE command_status='submitted';
