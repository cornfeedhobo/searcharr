# PostgreSQL data model

Searcharr starts with an empty PostgreSQL database. The eight tables below are the
application state. A separate schema version ledger belongs to the migration runner.
Use identity bigint primary keys named id except where specified, bigint for remote IDs
and sizes, integer for counters, boolean flags, text for names and enums with CHECK
constraints, and timestamptz for instants. Fields are required unless marked ?.
Use explicit foreign keys. Cascades follow ownership, never inferred title matches.

## Tables

| Table | Fields and invariants |
|---|---|
| instances | id, name, type, url, api_key (versioned ciphertext in bytea), enabled, search_missing_enabled, search_upgrades_enabled, interval_minutes, retry_hours, rate_window_minutes, rate_cap, missing_per_run, upgrades_per_run, seconds_between_actions, hours_after_release, search_order, missing_mode, upgrade_source, quiet_start? and quiet_end? (time without time zone), search_again_after_profile_change, checked_search, checked_search_settings (JSONB object), dry_run_round (nonnegative, initially 0), dry_run_round_started_at?, profile_fingerprints (JSONB object, initially empty), profile_fingerprints_baseline? (JSONB object), connection_status (unknown, online, offline, error), last_seen_at?, created_at, updated_at |
| app_settings | key text primary key, value text. Store token_version, key_source, key check and only in database-key mode the generated encryption and signing secrets. Never store the external secret |
| search_history | id, instance_id → instances, instance_name snapshot, skill, wanted_count, triggered_count, verified_count (nonnegative, initially 0), started_at, finished_at?, status, error_message? (also carries operational notes) |
| search_history_items | id, run_id → search_history, title, arr_id?, item_type, command_id?, command_status, cache_key (empty if unowned), created_at, verified_at?, last_checked_at? |
| searched_items | id, instance_id → instances, cache_key, title, item_type, searched_at, profile_fingerprint?, grabbed_at?, no_results_at?, history_item_id? → search_history_items ON DELETE SET NULL. Unique (instance_id, cache_key). At most one of the two special timestamps is set |
| checked_search_log | id, instance_id → instances, run_id? → search_history ON DELETE SET NULL, mode, skill, arr_id?, cache_key, title, created_at, outcome, arr_pick?, pick?, pick_indexer?, pick_score?, pick_size?, pick_quality?, candidates (ordered JSONB array, initially empty), error_message?, profile_fingerprint?, profile_id?, dry_run_round?, settings_fingerprint? |
| checked_search_pauses | Primary key (instance_id → instances, cache_key), failures (positive), paused_until |
| activity_log | id, instance_id? → instances, instance_name, level (debug, info, warn, error), skill?, message, created_at. System entries may have no instance |

- Store the [normalized URL](contracts/http.md#instance-configuration). Enforce
  `UNIQUE (type, url)` on all instances, including disabled ones, in the initial
  versioned migration. App type is fixed. Confirmation of a move is request-only.
- All instance references cascade on instance deletion. Run deletion cascades to items.
  The two SET NULL links keep progress and decisions independent of history retention.
- [Instance validation](contracts/http.md) defines the field defaults, integer limits,
  enum sets and conditional checks. Mirror bounds and cross-field constraints in SQL.
  Validate the checked settings object using [the rule contract](contracts/checked-search.md).
  Compare normalized, typed settings for fingerprints. Never hash JSONB display text.
- Skill on runs and decisions is search_missing or search_upgrades. Item types are
  movie, episode, season, series. The [key formats](contracts/scheduling.md) include
  distinct upgrade and season-hold keys. Fingerprints are 16 lowercase hex characters.
  Store profile maps by decimal profile ID. Null baseline means never read. An empty
  successful snapshot is distinct.
- Run status starts running. Finish as error, pending, success, partial, failed or
  unverified per [verification](contracts/scheduling.md). Each submitted item with
  a command ID can move once to completed, failed or expired. Direct failures and
  expired successes without IDs are terminal. A lost or unreadable ordinary reply creates a terminal
  `unknown` item with no command ID, verification time or poll time. Its progress row
  references the item and has neither special timestamp. Checked outcomes settle as grabbed,
  no_hit or failed when an item is due. Never create legacy rows on a new install.
- Decision mode is dry_run or active. Only dry runs carry round numbers. Outcomes
  and allowed candidate fields are exactly the [outcome table](contracts/checked-search.md).
  Keep no raw remote objects or release identifiers.

## Transactions and concurrency

1. Serialize migrations before workers start. Use ordered embedded SQL migrations
   and record each version within the same transaction. Fail startup on incomplete,
   incompatible or failed schema. Test repeated starts and failed upgrades.
2. Use short transactions at read committed with explicit locks for read-modify-write.
   Lock the instance for an edit, round reset or profile refresh. Increment the round
   atomically. On creation in dry_run mark the start time. A running check keeps its
   captured round. Serialize progress reset with result writes for the affected
   instances, acquiring locks in ID order. Never hold a transaction over a remote call.
   Compare the requested destination with the locked row. On a confirmed move update
   URL and encrypted key together, preserving ID, progress and pending search items.
   Map only the destination constraint's unique violation to 409. Roll back rejected
   edits before changing runtime state.
3. Insert the run with `wanted_count=0` before selection. Commit the selected count
   immediately after selection and before issuing any search. Stop if the commit
   fails. For an accepted native command with an ID or an unknown outcome, insert
   the item with RETURNING id and upsert its progress owner together. For a completed check,
   write the decision, pause update or removal, applicable item, progress and optional
   season hold in one transaction. Replace special timestamps on every upsert while
   preserving a known fingerprint if a new one is absent.
4. Lock the parent run before item changes and aggregate updates. Compare the old
   status before settling a submitted item. On verified failure, delete progress only
   where instance, key and history_item_id still match. Keep rows for expired commands.
   Use the same lock order for finishing a run and verifying its last item.
5. A lost commit acknowledgement is ambiguous. Re-read by run and target plus command
   ID when present before replaying local persistence. Never replay the upstream write.
   If evidence cannot be resolved, halt affected work and surface the uncertainty.
6. Use parameterized queries. Fetch each paginated count and result under one snapshot.
   Stream CSV in bounded batches in a read-only repeatable-read transaction. Cancel
   and release its connection on disconnect. Enforce descending ID ties for stable pages.
7. Retain the newest MAX_LOG_ENTRIES by created_at then id. Prune history by started_at,
   decisions by created_at, and progress by its eligibility rules. Preserve pending
   work and current preview rows. Keep elapsed pauses until 24 hours after expiry
   for escalation. Resetting progress also clears pauses in the same transaction.

## Access paths and tests

Index run (instance_id, skill, started_at DESC, id DESC), items (run_id, id),
submitted items (command_id, id) where command_status='submitted',
progress (instance_id, searched_at DESC, id DESC), decisions (instance_id, created_at
DESC, id DESC) and (instance_id, mode, dry_run_round, cache_key), activity
(created_at DESC, id DESC). Cover foreign-key cleanup, including progress owner and
decision run links. Check global list plans against realistic synthetic page counts.

| ID | PostgreSQL integration check |
|---|---|
| DB-01 | Start empty, start again, inject a failing migration. Previous version and all prior data remain usable |
| DB-02 | Roll back after each intermediate insert of a checked grab. Observe either all intended rows or none |
| DB-03 | Race verification of an older failed item with a new submission for the same key. Only the new owner remains |
| DB-04 | Clear and age history mid-export. Preserve submitted items, search blocks and current round. CSV sees one consistent set |
| DB-05 | Restart across a repeated local hour. Deadlines use elapsed time and quiet hours use the local clock |
| DB-06 | Enable external secret mode, restart with wrong or absent secret. Reject startup before scheduling. Verify rollback of failed re-encryption |
| DB-07 | Fail application database operations before a trigger and during recording while retaining the ownership session. Verify readiness 503, refusal of new mutations, recovery without resending, and return to 200. Report unresolved state. Separately drop the ownership session and verify shutdown |
| DB-08 | Race creates, then race edits to one free destination, including a disabled entry. Exactly one wins each race. The loser returns 409 without changing credentials or progress. A confirmed move preserves pending verification and progress after restart |
| DB-09 | Lose an ordinary search reply. Inject rollback between item and progress writes, then recover in-process. Observe one command POST and one committed pair. Restart and clear history. The normal search block survives with a null owner |

Keep the [verification cursor](contracts/scheduling.md#history-verification-and-recovery)
and upper command ID in memory per instance. Join items to their run to scope the
scan. A failed poll advances the cursor without updating the item’s check time.
Keep the committed `search_history.wanted_count` during recovery. Recompute
`triggered_count` and `verified_count` from persisted items. Commit both counts,
diagnostic, finish time and status together.

Queue details, manual proposals, login throttle counters, live viewers, rate windows,
last search start times for spacing, unsaved submissions, import command tracking,
confirmation tokens and both action guards are process-local. Bind each [single-use token](contracts/imports.md#actions-and-race-handling)
to the instance, revision and download. Discard expired or invalidated tokens.
Never persist tokens in activity records.
Key guards by instance ID and download ID. Retain action kind and deadline. Only an
import guard needs the prior command IDs. See [restart limits](plan.md#restart-limits-and-cutover).
