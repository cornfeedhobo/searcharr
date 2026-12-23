CREATE TABLE searched_items (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 instance_id bigint NOT NULL REFERENCES instances ON DELETE CASCADE,
 cache_key text NOT NULL,
 title text NOT NULL,
 item_type text NOT NULL CHECK(item_type IN ('movie','series','season','episode')),
 searched_at timestamptz NOT NULL DEFAULT now(),
 profile_fingerprint text CHECK(profile_fingerprint ~ '^[0-9a-f]{16}$'),
 grabbed_at timestamptz,
 no_results_at timestamptz,
 history_item_id bigint REFERENCES search_history_items ON DELETE SET NULL,
 UNIQUE(instance_id,cache_key),
 CHECK(grabbed_at IS NULL OR no_results_at IS NULL)
);
CREATE INDEX progress_page ON searched_items(instance_id,searched_at DESC,id DESC);
CREATE INDEX progress_owner ON searched_items(history_item_id);
CREATE TABLE checked_search_pauses (
 instance_id bigint NOT NULL REFERENCES instances ON DELETE CASCADE,
 cache_key text NOT NULL,
 failures integer NOT NULL CHECK(failures>0),
 paused_until timestamptz NOT NULL,
 PRIMARY KEY(instance_id,cache_key)
);
