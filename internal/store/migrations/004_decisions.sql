CREATE TABLE checked_search_log (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 instance_id bigint NOT NULL REFERENCES instances ON DELETE CASCADE,
 run_id bigint REFERENCES search_history ON DELETE SET NULL,
 mode text NOT NULL CHECK(mode IN ('dry_run','active')),
 skill text NOT NULL CHECK(skill IN ('search_missing','search_upgrades')),
 arr_id bigint,
 cache_key text NOT NULL,
 title text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 outcome text NOT NULL CHECK(outcome IN ('would_grab','grabbed','grab_uncertain','grab_failed','error','changed_meanwhile','no_results','no_clean_hit')),
 arr_pick text,
 pick text,
 pick_indexer text,
 pick_score integer,
 pick_size bigint,
 pick_quality text,
 candidates jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(candidates)='array'),
 error_message text,
 profile_fingerprint text CHECK(profile_fingerprint ~ '^[0-9a-f]{16}$'),
 profile_id bigint,
 dry_run_round bigint CHECK(dry_run_round>=0),
 settings_fingerprint text CHECK(settings_fingerprint ~ '^[0-9a-f]{16}$'),
 CHECK((mode='dry_run')=(dry_run_round IS NOT NULL))
);
CREATE INDEX decisions_page ON checked_search_log(instance_id,created_at DESC,id DESC);
CREATE INDEX round_lookup ON checked_search_log(instance_id,mode,dry_run_round,cache_key);
CREATE INDEX decision_run ON checked_search_log(run_id);
