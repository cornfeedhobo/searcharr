# Scheduling, selection and verification

These rules cover Searcharr's Go workers and PostgreSQL state. Remote paths below are relative to the configured Sonarr or Radarr base URL plus `/api/v3`. All operations belong to one instance. Equal remote IDs on different instances must never interact.

## Scheduling and control

| Job | First due after start, save or enable | Cadence | Default |
|---|---|---|---|
| `search_missing` | From its own last start | Configured interval | On, every 15 minutes, 5 candidates |
| `search_upgrades` | From its own last start | Four times that interval | Off, 1 candidate |
| `health_check` | 10 seconds | 5 minutes | On for enabled instances |
| `verify_commands` | 30 seconds | 2 minutes | On for enabled instances |

- For each search use the later of now + 30 seconds and its most recent persisted start + cadence, regardless of outcome. With no readable history wait one cadence. Coalesce missed ticks, allowing 60 seconds of lateness. Never replay a backlog of ticks.
- Read current job flags at each tick. Flag changes apply without interrupting work. Quiet hours use local wall time in the configured zone, start inclusive and end exclusive, wrapping overnight. Equal bounds or a missing bound disable the window. Skip automatic searches during it and log one informational message per window. Keep health and verification running. Skips advance the next enabled search time. With neither search enabled, publish no next search.
- A forced run may run once on a disabled instance. It bypasses job flags, quiet hours, ordinary retry cache and missing release delay. It still respects availability, candidate limits, rate cap, duplicate protection, checked-search safety gates and dry-run round membership. A zero job limit sends nothing.
- Reserve one execution per instance and job **before** acknowledging a manual start. Reject duplicates immediately and release ownership on every exit. Different jobs may overlap. Saving settings retains active work, job ownership and rate usage. Disabling or shutting down cancels work including one-off runs and interrupts delays. Stop before the next action. On delete, wait up to 15 seconds for idle. On timeout keep the instance and restore its prior scheduling.
- Share one rolling allowance per instance across missing and upgrade searches, including forced runs. Default to 25 actions per 60 minutes. Stop when full. Return a slot only for a proven non-send or explicit refusal. Keep it on a lost or unreadable reply.
- Apply `seconds_between_actions` (default 2, zero disables spacing) between consecutive starts of native command submissions and interactive release searches on that instance. Measure elapsed time with a monotonic clock. Wait interruptibly, then atomically recheck capacity and spacing, reserve one slot and record the start. A cancelled wait consumes no slot. Preserve usage and the last start across edits and enable cycles. Restart clears both.
- Charge the interactive search once per title. The subsequent grab, health checks, verification and manual import or discard actions use neither the search allowance nor its spacing.
- Health reads `/system/status`. Record online and last seen on success, error on rejected credentials, offline on connection failures, redirects or other HTTP failures. A failed scheduler start exposes an error with no countdown. Only searches drive running state. Show the latest finished run's wanted, triggered and verified counts together, also after restart. Last sync excludes execution errors and paused checks.

## Missing titles

Fetch `/wanted/missing` with `monitored=true`. Request `includeSeries=true` for Sonarr. Allow 60 seconds for pages with embedded series. Retain only the series ID, name, type and quality profile. Filter records already holding a file. Apply availability, date, cache and checked-search exclusions before filling the requested count. Keep scanning past skipped records within the page budget.

1. Radarr excludes a movie with `isAvailable=false` and any reported cinema, digital or physical date, even on force. Missing or null availability and completely undated movies pass this gate.
2. Use the earlier valid digital or physical release, then cinema if neither exists. Sonarr uses `airDateUtc`. Parse offsets and treat unzoned timestamps as UTC. Missing or invalid dates do not impose a delay. When enabled, wait until release + configured hours (default 9). Zero skips the delay.
3. With `random`, probe total at page size 1, shuffle pages and then records. For limit N use page size S = min(250, max(50, 10 × N)). Visit at most max(10, ceil(4 × N / S)) pages. A first-page failure fails collection. A later page failure preserves candidates with a warning.
4. For `oldest_first`, `newest_first` and `smart`, fetch all pages of 1,000, deduplicate IDs, sort locally and treat undated as oldest. Fail on read errors or over 1,000 pages. Smart repeats five random picks from the last 30 days, three random older picks and two oldest picks. Skip duplicates and fill empty buckets from remaining records in that bucket priority order.

### Command selection

Post one command per chosen target to `/command`. Keys use decimal remote IDs.

| Target | Command and fields | Missing cache key |
|---|---|---|
| Movie | `MoviesSearch`, `movieIds: [id]` | `mov:<id>` |
| Episode | `EpisodeSearch`, `episodeIds: [id]` | `ep:<id>` |
| Season | `SeasonSearch`, `seriesId`, `seasonNumber` | `sea:<series>:<season>` |
| Series | `SeriesSearch`, `seriesId` | `ser:<series>` |

- Sonarr defaults to `episode`. For `season_packs` and `smart`, choose at most one candidate per season. Search the season when at least half of monitored, already aired episodes are missing, otherwise search the candidate episode. Determine density via `/episode` by series and optionally season. Omit unknown air dates. Empty, unreadable or incomplete targeting data falls back to the single episode.
- For `show_batch`, choose at most one candidate per series. Apply the same threshold to the series excluding season zero, then to the candidate season, then fall back to the episode. Record the scope actually sent.
- Across all missing modes, take at most one anime episode total per run. Always search it alone. Other anime candidates consume no capacity. Checked Sonarr search requires episode mode and processes individual episodes.

## Upgrades

Use `monitored_items_only` by default. With `wanted_list_only`, use the cutoff source. With `both`, take up to N from each, cutoff first, deduplicate by upgrade key across sources, shuffle and keep N. If every requested source fails, mark the run as an error. Otherwise name failed sources and use available results.

| Source | Eligibility and sampling |
|---|---|
| Cutoff, either app | Probe `/wanted/cutoff` with monitored filtering. Shuffle all page numbers and records, sampling up to 20 pages of max(50, 5 × N). Request embedded series on Sonarr data pages. Require a file on Radarr. Handle page failures as for random missing. |
| Monitored Radarr | Shuffle `/movie?monitored=true` records with an ID and a file. Reject explicitly unmonitored movies even if returned. |
| Monitored Sonarr | Require fresh profiles. Read `/series` with a 60-second timeout. Shuffle monitored entries with files, upgrades allowed and an integer cutoff score. Read `/episode?seriesId=…&includeEpisodeFile=true` for at most ten series. Stop early at 20 × N eligible distinct candidates. Require a monitored episode with a file whose integer `customFormatScore` is strictly below `cutoffFormatScore`. Select lowest scores first across the sample, randomizing ties before limiting. Warn on individual episode-list failures. Fail the source if profiles or series cannot be read or every attempted episode list fails. |

Radarr upgrades use movie commands. Sonarr upgrades use season commands when both series and season are known, else episode commands. Checked upgrades address individual movies or episodes. Use `upg:<id>` for movies and episodes, `upg:sea:<series>:<season>` for seasons. Consult both episode and season keys across mode switches. A checked Sonarr upgrade grab also places `upg:sea-hold:<series>:<season>` to prevent a later season command from repeating the grab. Other checked episodes do not consult that hold.

## Retry and profile rules

- Scope cache rows by instance and key. Batch lookups. Zero retry hours keeps ordinary searches blocked until reset or a qualifying profile change. Positive retry hours release at the deadline. A missing episode also checks applicable season and series keys across modes. Such a key covers only episodes with no known air date or whose air date plus the configured delay was at or before that search.
- For a checked grab still on a missing or cutoff list, use its own retry period (default 7 days), even with a shorter ordinary retry. Monitored upgrade sources use ordinary retry for grabs. A checked empty result on any source expires at the earlier enabled deadline. Profile changes can release these entries sooner. Dry runs use their own per-round records keyed by title, profile and rule settings even on force.
- Refresh `/qualityprofile`, `/customformat`, `/releaseprofile`, `/qualitydefinition` and `/config/indexer` once per nonempty-limit run after any checked-mode preflight. Allow 60 seconds each. Require four lists and an object. On failure retain the last complete snapshot. Never infer fresh upgrade permission from stale profiles.
- Fingerprint each profile's ordered quality hierarchy, cutoff, allowed upgrades, format scores and thresholds, language and shared rules. Shared rules include custom format specifications, required and ignored release terms, tags, enabled and indexer constraints, quality size limits, indexer age, maximum size, retention and applicable hardcoded subtitle rules. Normalize unordered inputs, equate zero and absent size limits and exclude display fields. Use the source's canonical compact sorted UTF-8 JSON and first 16 hexadecimal SHA-256 characters. Verify fixtures against `backend/checked_search/fingerprint.py`.
- Keep first complete fingerprints as baseline and current values separately. Default to reopening only affected cache entries on change. Treat an absent stored fingerprint as baseline. Unknown current profiles preserve blocks. When automatic reopening is off, still refresh fingerprints for dry runs. Resolve from the movie or embedded series. If a selected episode lacks its profile, fetch its series once per run for storage. Preserve a known fingerprint on an update lacking one.

## History, verification and recovery

Create a running record with `wanted_count=0` before selection. Immediately after selection, commit the number of selected candidates as `wanted_count` before the first native command or interactive release search. If that write fails, stop without searching. Keep the selected count even if the run stops early.

For native commands count accepted requests as triggered. In checked active mode count confirmed grabs and no-hit decisions as triggered. Dry runs count zero triggered. Record the title, actual target, item and applicable progress together in one PostgreSQL transaction. Log errors separately from upstream results.

For ordinary command submissions, a 2xx response establishes acceptance only with a complete, valid JSON object. An empty body (including 204), truncated JSON, malformed JSON or a non-object response after possible delivery leaves the outcome unknown.

| Ordinary command result | History and counts | Rate and progress |
|---|---|---|
| Valid 2xx object with command ID | `submitted`, count triggered and poll by ID | Charge once and set the normal search block |
| Valid 2xx object without ID | `expired`, count triggered, skip polling | Charge once, no block |
| Proven non-send or explicit refusal (3xx/4xx) | `failed`, no trigger or poll | Return the slot, no block |
| Lost or unreadable reply after possible delivery, including a read timeout or 5xx | Terminal `unknown` without ID. Skip polling and leave triggered and verified counts unchanged | Charge once and set the normal search block |

For `unknown`, show the uncertainty in history. Never resend to resolve it. Positive
retry hours expire normally. With zero retry hours the block lasts until a reset or
qualifying profile change. Force still respects the shared cap. An unknown item alone
leaves a finished run `unverified` and does not count as a failed submission.

If recording an accepted or unknown result fails, stop the run as error, retain the submission and suppress ordinary reselection. Retry recording before subsequent selection, using the original run if present. Never repeat the remote action to fix a bookkeeping failure. Missingarr's recovery buffer is process-local, so a crash between external acceptance and commit can leave the outcome unknown.

Poll up to 50 submitted native commands **per instance per pass** via
`/command/{id}`. Both manual and scheduled passes use the same in-memory cursor.

1. At the start of a traversal, capture the highest pending command ID for this
   instance. Visit submitted commands through that bound in ascending command ID
   order, breaking ties by history item ID.
2. Advance the cursor after every attempted read, including failures. Resume
   strictly after the last attempted pair on the next pass. A failed read changes
   neither `last_checked_at` nor expiration eligibility.
3. Once the bounded set is exhausted, start a fresh traversal on the next pass.
   Do not wait for a removed or settled boundary item. A restart starts a fresh
   traversal without resubmitting any search.

Read the case-insensitive `status` field. Ignore `result`.

| Answer | Outcome |
|---|---|
| Completed | `completed` |
| Failed, aborted, cancelled, orphaned | `failed`. In the same transaction release only the cache row still owned by that item. |
| HTTP 404 | `expired`. Keep the cache. |
| Other HTTP 200 object | Keep submitted and mark checked. Expire if that answer arrived at least 24 hours after item creation. |
| Network failure, invalid response, redirect or other status | Keep submitted without advancing its check time or consuming its grace period. |

Check remote status before expiring old work. Count `completed`, `grabbed` and `no_hit` as verified. Ignore legacy items. Execution errors, all submissions failing, or cancellation before any successful handling yield `error`. Otherwise use `pending` while any submission remains, `success` for all verified or no items, `partial` for some verified, `failed` for none verified with any failure, else `unverified`. A deliberate checked pause is successful with a reason. Verification settles pending runs only, preserving execution errors.

At startup, preserve the committed `wanted_count` of each interrupted run. It
remains zero if selection never committed. Recompute `triggered_count` and
`verified_count` from stored items using the normal counting rules above.
A native command accepted with an ID still counts as triggered if it later
fails verification. A direct refusal never counts as triggered.
Apply the first matching row below. Record an interruption diagnostic and finish
time with the counts and status. Preserve existing terminal states, including
execution errors. Never resubmit a command during recovery.

| Stored items | Recovered run status |
|---|---|
| None | `error` |
| Any still submitted | `pending` |
| All verified | `success` |
| Some verified | `partial` |
| None verified and at least one failed | `failed` |
| Only expired or unknown | `unverified` |

At startup and hourly, including disabled instances, remove expired cache entries while protecting live grab holds, prune pauses expired at least 24 hours ago and apply history retention to finished runs and checked logs. Keep current dry-run records, open runs, pending runs and any run with submitted items. Zero retention days disables age-based history removal. Housekeeping sends no remote requests.

## Acceptance scenarios

Use a controllable clock, deterministic sampling, a fake remote and an isolated PostgreSQL database. Test names below refer to Missingarr's `tests/` directory.

| ID | Setup and action | Expected result | Reference |
|---|---|---|---|
| SCH-01 | Restart at 12:00 with a 15-minute cadence, missing last started 11:00 and upgrades 11:30 | Due at 12:00:30 and 12:30 respectively | `test_f6_first_run.py` |
| SCH-02 | Set quiet hours 23:00–06:00 and advance through midnight | Skip both automatic searches, log once, continue health and verification, allow searches at 06:00 | `test_f7_quiet_hours.py`, `test_p1_control.py` |
| SCH-03 | Race two forced starts of one job, then run both search jobs with one rate slot left. Separately test [shared spacing](#shared-spacing) with spare capacity | One same-job start succeeds and at most one action consumes the last slot across jobs, even after a save. Both jobs share one spacing deadline | `test_p1_control.py`, `test_p1_runtime.py` |
| SCH-04 | Force two unavailable Radarr titles, one dated and one undated | Only the undated title qualifies | `test_p2_radarr_availability.py` |
| SCH-05 | Put the oldest uncached episode on the last page and two anime episodes before a standard title | Global oldest is reachable and a second anime cannot displace a standard candidate | `test_p2_search_missing.py`, `test_f5_anime.py` |
| SCH-06 | Two of four aired, monitored episodes missing plus five future episodes | Season search qualifies. A later episode airing after that search remains eligible | `test_p2_cache_rules.py` |
| SCH-07 | Use a Sonarr cutoff of 10 and files scoring 10, 9 and −1 with one monitored upgrade slot | Select −1. If profiles fail, use a healthy cutoff source in both mode and warn | `test_j1_sonarr_upgrade_source.py` |
| SCH-08 | With permanent caching, rename a profile, then change its score threshold | Rename preserves the block. Changed threshold reopens affected titles only | `test_g1_fingerprint.py`, `test_g3_runner.py` |
| SCH-09 | Fail persistence immediately after a command succeeds, then restore PostgreSQL before the next run | Count one trigger, stop early, repair records without repeating the POST | `test_p2_base.py` |
| SCH-10 | Return 503 after 25 hours, then completed. Separately fail an old command after a newer search of its title | First command completes. Old failure leaves newer cache ownership intact | `test_p3_verify.py`, `test_g2_history.py` |
| SCH-11 | Restart with an interrupted run containing a submitted item and an empty interrupted run, then run retention | Preserve the first pending verdict, mark the second error and keep live holds | `test_p3_history.py`, `test_p3_housekeeping.py` |
| SCH-12 | With cap one and retry zero, record the POST then drop the reply. Try a scheduled run and force before and after the rate window expires | One charged attempt, one unknown item, zero triggered and verified, no poll. Scheduled runs skip both times. Only the later force can send. Repeat with refusal and the [response cases](#ordinary-command-responses) below | Searcharr FR-005 |
| SCH-13 | Seed 120 submitted commands on one instance. The first 50 always return 503 and the other 70 return completed. Run three passes | Poll at most 50 per pass. Verify all 70 healthy items. The first 50 stay submitted with unchanged check times. The next pass wraps | Searcharr FR-005 |
| SCH-14 | Seed an interrupted run for each recovery row, including a mix of submitted and verified items, and an existing execution error. Restart twice before polling. Include the [interrupted selections](#interrupted-selections) below | Both starts yield the same counts and statuses. Only runs with submitted items remain pending. Preserve the execution error. Send zero upstream mutations | Searcharr FR-005 |

### Shared spacing

For SCH-03, start a missing search at 0 seconds and request an upgrade immediately
on the same instance. With two-second spacing, the upgrade is still waiting at
1.999 seconds and starts at 2 seconds. A second instance can start at that same
instant. Repeat with forced runs and interactive searches. Cancel a waiting job
and verify no request or charge. With spacing zero, both ready jobs can start together when capacity allows.

### Ordinary command responses

For SCH-12, have the simulated app record each POST before returning the response.
Each row uses one slot. Only the submitted item is polled.

| Response | Item | Triggered | Normal block |
|---|---|---|---|
| 200 `{"id":42}` | submitted | 1 | Yes |
| 200 `{}` | expired | 1 | No |
| 200 `{"id":` (truncated) | unknown | 0 | Yes |
| 200 malformed JSON, empty body or `[]` | unknown | 0 | Yes |
| 204 empty body | unknown | 0 | Yes |

### Interrupted selections

For SCH-14, check these counts after each restart, before any further polling.

| Interruption point | Wanted | Triggered | Verified |
|---|---|---|---|
| Before selection completes | 0 | 0 | 0 |
| Five selected and committed, none submitted | 5 | 0 | 0 |
| Five selected, one submitted | 5 | 1 | 0 |
| Five selected, one completed | 5 | 1 | 1 |

Separately fail the selection count write. Expect zero native commands and zero
interactive release searches.
