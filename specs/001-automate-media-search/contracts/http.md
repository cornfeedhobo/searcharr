# Operator interface and HTTP contract

Applies to FR-001–012. Paths below are Searcharr paths. For outgoing requests, append
`/api/v3` and the paths in [scheduling](scheduling.md), [checked search](checked-search.md)
and [imports](imports.md) to the configured base, retaining any subpath. Send
`X-Api-Key` only to that instance. Do not follow redirects. Default timeout 10 seconds
unless overridden in the contracts. Never echo upstream bodies in errors. Bind the
URL and key to the same configuration snapshot for each outgoing request. Never
add idempotency headers or retry a mutation after possible delivery.

## Readiness

Use public `GET /api/health` for readiness. Keep liveness independent of database
availability. Sonarr and Radarr outages affect their own cards only.

| State | HTTP | JSON |
|---|---|---|
| Ready | 200 | `{"status":"ok","app":"Searcharr","version":"dev"}` |
| Storage unavailable with ownership retained | 503 | `{"status":"degraded","app":"Searcharr","version":"dev","reason":"storage_unavailable"}` |

Return the actual build version. Never include connection strings, credentials,
database errors or upstream bodies. Refuse mutations during the outage. Restore
readiness after storage recovery. Losing the ownership session requires shutdown.

## Access and sessions

Built-in login is enabled by default. With `AUTH_DISABLED=true`, the proxy
handles login. Searcharr skips cookies and retains origin and storage checks.
If `FORWARDED_ALLOW_TOKEN` is nonempty, require exactly one matching
`X-Forwarded-Token` header even from trusted IPs. Return 403 on failure.
Exempt only `HEAD /login` and `GET` or `HEAD /api/health`. An unset or empty
token permits direct access, including live streams.
`HEAD /login` still returns 200 for liveness, `GET /login` redirects to `/`,
and the login and logout POST handlers are disabled. The session rules below
apply only with built-in login.

- Public access covers `GET /api/health`,
  static assets under `/static/` and `GET /login` and `POST /login`. All other routes require login,
  including `/api/docs`, `/openapi.json` and the live stream.
- Unauthenticated pages redirect 302 to login with a URL-encoded local `next` including
  the query. API requests receive JSON 401. HTMX requests get 401 with `HX-Redirect`
  targeting login and return to the local page, using `HX-Current-URL` for API polls.
  Reject external, double-slash, slash-backslash and control-character destinations,
  falling back to `/`.
- Apply Go's `http.CrossOriginProtection` before authentication, including login
  and logout. For unsafe methods, accept `Sec-Fetch-Site` values `same-origin` or
  `none`. If absent, compare the Origin host and port to Host, ignoring scheme.
  Allow clients omitting both headers. Return 403 on failure.
- Use `X-Forwarded-For` only for login throttling. Trust the immediate peer if
  it matches `FORWARDED_ALLOW_IPS` or supplies a single `X-Forwarded-Token`
  matching a configured nonempty `FORWARDED_ALLOW_TOKEN`. Walk right to left
  through trusted proxy IPs and stop at the first untrusted or invalid address.
  Otherwise use the connection peer.
- Login form fields are `username,password,next=/,remember=false`. Compare plain secrets
  in constant time or verify bcrypt ($2a$, $2b$, $2y$, first 72 bytes). Malformed hashes
  fail startup. Invalid login attempts return generic 401. After five failures from one address, throttle
  for 30 seconds, doubling to 900 seconds. Return 429 with `Retry-After` in seconds
  while locked. Clear on success or an hour of inactivity.
- Success returns 302 to validated next. Use signed HttpOnly SameSite=Lax cookies,
  Secure when configured. Bind sessions and remember tokens to username, password
  and persistent token version. Reject timestamps over five minutes ahead.
- Enforce expiration on the server. Sessions expire exactly eight hours after
  issuance. Activity never extends them. A remember token expires 30 days after
  the original login. It can restore a session on a new request without extending
  that deadline. Credential changes and global logout revoke both token types.
  `POST /logout` revokes every device, clears cookies and redirects 303 to login.
  No logout by GET.
- Return JSON unless indicated. Success defaults to 200. Report safe errors under
  `detail`. Reject invalid fields, enums and pagination with 422. Never echo secrets
  in validation errors. Escape text and attributes from every remote and user field.

## Instance configuration

Use snake_case JSON. Create requires name, type, URL and a trimmed nonempty API key.
PUT is a form replacement. It requires name, type and URL. Missing ordinary settings
take their create defaults. Omitted or null checked mode, checked settings and profile
change flag retain stored values. Validate the merged result.

| Field | Default | Validation |
|---|---|---|
| name | required | Trim, 1–100 characters, no ASCII controls or DEL |
| type | required | sonarr or radarr. Reject a change with 422. Use a new connection for a different app type or library |
| url | required | Trim and strip trailing slashes. HTTP(S) host with valid port if present. No user info, query or fragment |
| api_key | required on create | On update blank, null, omitted or eight asterisks keep current key. A different normalized URL requires a fresh key or 400 |
| confirm_same_library | false | PUT only, boolean. A changed normalized URL also requires explicit true or 400. Never store or echo this field |
| enabled, search_missing_enabled, search_upgrades_enabled | true, true, false | booleans |
| interval_minutes | 15 | 1–10080 |
| retry_hours | 0 | 0–87600 |
| rate_window_minutes | 60 | 1–525600 |
| rate_cap | 25 | 1–1000000000 |
| missing_per_run, upgrades_per_run | 5, 1 | 0–100000 each, minimum 1 for an enabled job |
| seconds_between_actions | 2 | 0–3600 |
| hours_after_release | 9 | 0–87600 |
| quiet_start, quiet_end | null | Empty means null. Normalize hour and minute to HH:MM, 00:00–23:59 |
| search_order | random | random, smart, newest_first, oldest_first |
| missing_mode | episode | episode, season_packs, show_batch, smart |
| upgrade_source | monitored_items_only | wanted_list_only, monitored_items_only, both |
| search_again_after_profile_change | true | boolean |
| checked_search, checked_search_settings | off, default object | [Mode, bounds and rule defaults](checked-search.md). Reject checked Sonarr outside episode mode |

Use the same trimmed, trailing-slash-free URL for storage, comparison and requests.
Preserve subpath case and escaped separators. Compare the pair of type and normalized
URL against every other connection, including disabled ones. A duplicate on create
or edit returns 409. Leave settings, keys, running work and progress intact on rejection.

Show the old and proposed addresses on a move. Ask the operator to confirm they
serve the same library. Leave the box unchecked initially and clear it whenever
the address changes. On success keep the instance ID, progress, pending search commands
and rate usage. Use the new URL and fresh key together for subsequent requests.
Invalidate manual import views and tracking per the [imports contract](imports.md).

All limits are inclusive integers. Return effective settings, ID, status, timestamps,
round and profile metadata. Always mask the key as `********` or empty and include
`api_key_set`. Never populate the edit form with a real key.

## Routes

In the following tables prefix paths with `/api`. Braces denote path values.
Parameters are query parameters unless a body is specified.

| Method and path | Inputs and result |
|---|---|
| GET /instances | Array ordered by type then name. Include agent_state |
| POST /instances | Instance JSON → 201 public instance. Schedule if enabled |
| GET /instances/{id} | Public instance with agent_state |
| PUT /instances/{id} | Instance JSON → updated public instance. Reload, retaining runtime limits |
| DELETE /instances/{id} | Stop safely, then cascade owned records and return 204. Busy timeout 409 |
| POST /instances/{id}/toggle | enabled → {enabled}. Start or cancel schedules |
| POST /instances/{id}/toggle-skill | skill=missing or upgrades, enabled → {status,skill,enabled}. Unknown skill 400, zero limit on enable 409 |
| POST /instances/{id}/trigger | skill=search_missing by default, also search_upgrades, health_check, verify_commands. force=true by default → {status:"triggered",skill}. Unknown 400, busy 409 |
| POST /instances/{id}/checked-search/reset-dry-run | Advance round → {status:"reset",dry_run_round_started_at} |
| GET /instances/{id}/status | {connection_status,last_seen_at,agent_state}. Fall back to persisted status and empty state when stopped |
| GET /instances/{id}/test | Read upstream system/status → {status:"online",version,appName}. Upstream 401/403 → 401 invalid key, timeout 504, unreachable 503, redirect, invalid answer or other failure 502 |

Unknown instances return 404. Invalidate import views and pending action revisions
on successful edits, toggles and deletion. Agent state includes status (starting, scheduled,
running, quiet, off, error), next_run_at, last_wanted, last_triggered, last_verified,
last_sync, connection_status and last_seen_at. Use a zoned instant for the countdown.

### Lists, counts and streams

List GETs return arrays in descending time then ID order. Accept optional instance_id.
Use offset ≥0 default 0 and limit ≥1 with default/max below. Counted lists return
`X-Total-Count` for the whole filtered set. The q filter matches literal trimmed
substrings of title or instance name, case-insensitive, at most 200 characters.
Escape wildcard characters. Item types are movie, episode, season or series.
Search skills are search_missing and search_upgrades.

| Method and path | Limit | Counted | Filters and representation |
|---|---|---|---|
| GET /history | 50/200 | no | skill. Run, counts, timestamps, status and diagnostic |
| GET /history/items | 500/1000 | yes | skill, item_type, q. Item and command joined to run status, instance, skill and app type. Item ID ascending within run |
| GET /searched | 100/500 | yes | item_type. Progress rows plus instance name |
| GET /activity | 100/500 | no | level and debug=false. Exclude debug unless enabled |
| GET /checked-search | 50/200 | yes | mode, outcome, q, only_differences=false, current_round=false. Decisions with candidates, rejected_count, profile_changed and settings_changed |

- For the checked list and CSV, `current_round=false` includes all retained
  decisions. With `true`, include each instance’s current dry-run round and all
  active decisions. Apply the other filters in either case. There is no individual
  historical round selector.
- `GET /searched/count` returns {total} for an instance_id or an array of
  {instance_id,instance_name,total} groups with entries.
- `DELETE /searched` and `DELETE /searched/{id}` clear progress and error
  pauses globally or per instance. Return {deleted} counting progress rows.
- `DELETE /history` returns {status:"cleared",deleted,kept_open}. Preserve running,
  pending and still-submitted work. `DELETE /activity` clears only activity and
  returns {status:"cleared"}.
- `GET /activity/stream?debug=false` sends new JSON events as text/event-stream.
  Disable caching and proxy buffering. Send an idle comment every 30 seconds.
  Drop overflow per slow viewer after 500 queued events. Release on disconnect or
  shutdown. With built-in login, close live streams on session expiry or revocation,
  even with a remember token. Require authentication on reconnect. Retrieve historical
  entries separately.
- `GET /checked-search.csv` uses the decision filters without pagination. Download
  UTF-8 checked-search.csv. Prefix cells starting with =, +, -, @, tab or carriage
  return with an apostrophe. Header in order follows.

```csv
time,instance,mode,title,outcome,release,indexer,score,size,quality,verdict,reasons,notes,chosen,arr_would_grab
```

### Imports

| Method and path | Input → response fields |
|---|---|
| GET /imports | instances with id, name, type, enabled, queue_link, error, starting, downloads plus top-level checked_at. Each download includes a single-use `confirmation_token` |
| GET /imports/count | total, complete, per_instance with nullable count, checked_at |
| GET /imports/{id}/proposal | download_id → download_id, title, target, candidates, importable, why_not, uncovered_episodes, proposal_key, verdict, cached |
| POST /imports/{id}/import | JSON {download_id,proposal_key,confirmation_token} → state, command_id, files, title, target, message |
| GET /imports/{id}/commands/{command_id} | command_id, state, status, message |
| POST /imports/{id}/discard | JSON {download_id,blocklist=true,confirmation_token} → download_id, title, blocklist, queue_id |

Require download IDs of 1–200 characters and exactly 16 lowercase hex digits for
proposal keys. Both writes require the opaque token from the reviewed download.
Missing or malformed fields return 422. Return 409 for a reused, expired, invalidated
or mismatched token. See [confirmation rules](imports.md#actions-and-race-handling).
A lost upstream discard reply returns 504 on timeout or 502 for other
ambiguous replies, with `state="uncertain"` and a safe `detail` advising queue inspection.
Either guarded action returns 409. [Import rules](imports.md) define the deadlines.

## Browser acceptance

- **WEB-01** Sign in from two devices, test throttle, external next, cross-site POST,
  logout and credential changes. With a controlled clock check just before and at
  eight hours despite continuous polling. Check stream closure at expiry and
  revocation, and restoration just before but never at the original 30-day deadline.
  Verify no credentials appear in output, including a failed connection test and CSV.
- **WEB-02** Visit `/`, `/instances`, `/instances/new`, `/instances/{id}/edit` and
  `/instances/{id}/card`. Provide form bounds, defaults, tooltips, connection testing,
  two search toggles, force actions and deletion confirmation. Poll dashboard status
  every 5 seconds and update countdown each second. Show quiet, offline and busy states.
- **WEB-03** Check `/history`, `/searched` (Progressed), `/logs`, `/checked-search`
  (Pre-filter), `/imports` and `/help`. Filter, page and clear with confirmations.
  Compare counts with literal % and _ queries. Expand decisions and export. Verify
  log reconnect, debug opt-in and that a slow viewer cannot stall a search.
- **WEB-04** At widths ≤768 px use lists, bottom navigation for Dashboard, Imports,
  Pre-filter, Logs and More, and dismissible filter and More sheets. Include access
  to remaining pages, version, project link and sign-out. Preserve search and live
  controls. Support Escape, keyboard focus return, touch help, ≥44 × 44 px controls,
  ≥16 px inputs and safe-area clearance. Test both story viewports.
- **WEB-05** Change only trailing slashes with a blank key, then try a real move
  without each prerequisite in turn. Expect 200 then two 400s. Confirm with a fresh
  key and verify a pending search on the new host. It receives no old key. Changing
  app type returns 422.
- **WEB-06** Create and edit against a disabled connection's type and URL with an
  extra slash. Both return 409 and preserve all records. Editing its own name works.
