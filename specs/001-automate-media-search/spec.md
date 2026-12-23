# Feature Specification — Searcharr media search automation

**Feature** `001-automate-media-search` · **Created** 2026-12-22 · **Status** Draft

**Input** Decompose Missingarr 0.13.0 into a specification for Searcharr. Preserve the
operator workflows across multiple Sonarr and Radarr instances. See the [plan](plan.md)
for the requested platform and storage change.

Searcharr finds missing movies and episodes, looks for upgrades and helps an operator
resolve blocked imports. Sonarr and Radarr own quality preferences, indexers, downloads
and library files. An operator can delegate release selection to those apps, preview
an additional title check or let Searcharr request the first passing release.

## Clarifications

### Session 2026-12-22

- Q: When an operator changes a saved Sonarr or Radarr URL, what should happen to search progress and pending commands? → A: Keep both after the operator confirms it is the same library. A different library or app type needs a new connection.
- Q: If Searcharr sends an ordinary search command and loses the reply, when may it search that target again? → A: Apply the normal search block and allow force. Count the attempt against the rate cap and report the outcome as unknown.
- Q: If Searcharr loses the reply to a discard request, when should it allow another discard or import for that download? → A: Block both for ten minutes, then require fresh checks and explicit confirmation.
- Q: What should Searcharr do if monitoring is turned off or the assigned quality profile changes while it is choosing a release to grab? → A: Skip the grab, record the reason and leave progress unchanged.
- Q: Should Searcharr allow two connections for the same app type and normalized URL? → A: No. Reject duplicates on create and edit, including disabled connections.

## User Scenarios & Testing

### User Story 1 - Connect and control a library (Priority: P1)

As the operator I can sign in, register several libraries and see which are reachable.
This is the first usable slice because every action needs a verified destination.

**Independent test** Connect a simulated Sonarr and Radarr with different credentials,
one offline. Edit, pause, restart and delete them without running a search.

**Acceptance scenarios**

1. Given a new installation, when I open the dashboard, I must sign in. When I sign
   out on one device, subsequent requests on both devices require a new login.
   An ordinary session expires after eight hours, even with dashboard polling.
   Logout or expiry closes the live log stream.
2. Given a saved connection, when I edit its name with the key blank, the key stays.
   A change to the normalized URL requires a fresh key and my confirmation that the
   library is the same. Without both, the connection stays unchanged. After a move,
   progress and pending commands remain with the library. The old key never reaches
   the new host.
3. Given one offline app, when I test both, each card shows its own result. A paused
   app stays paused after restart. Deleting a busy app either stops it safely or leaves
   its record intact and tells me to retry.
4. Given a disabled Sonarr connection, when I create or edit another Sonarr connection
   with the same URL plus a trailing slash, the save fails and stored connections
   stay unchanged.

### User Story 2 - Find missing media and upgrades (Priority: P1)

As the operator I want a bounded search schedule for each library so my backlog
advances without flooding indexers. This is the core automation.

**Independent test** With a controlled clock, feed each app missing, already searched,
unavailable and upgradeable titles. Inspect the requested searches and subsequent decisions.

**Acceptance scenarios**

1. Given a monitored missing movie with a known release date, when Radarr reports it
   unavailable, even a forced run skips it. Once available and past the wait, it qualifies.
2. Given a season search before an episode aired, when that episode later becomes
   eligible, the old search does not suppress it.
3. Given a rolling limit of two, when missing and upgrade searches compete and I save
   settings, at most two searches start in that window. A second run of the same kind
   reports busy. Health checks still work.
4. Given a failed command, when the app confirms failure, release only the matching
   search block. A newer search for the same title remains protected.
5. Given a lost reply after sending an ordinary search and zero retry hours, the next
   scheduled run skips that target until a reset or qualifying profile change. A forced
   run can bypass the block if capacity remains.

### User Story 3 - Inspect results and manage retries (Priority: P1)

As the operator I can tell what ran, what the app confirmed and why a title is skipped.
This makes automation auditable and gives me control over retries.

**Independent test** Seed two libraries with pending, failed and successful searches.
Filter each view, follow live messages, clear history and reset one library's progress.

**Acceptance scenarios**

1. Given a submitted search, when it is still pending, clearing history preserves it.
   After verification, the displayed counts agree with its final items.
2. Given two libraries with the same title, when I reset one, only its search blocks
   and error pauses disappear. The dry-run round and history stay intact.
3. Given a phone-sized screen, when I open filters and inspect a result, all actions
   are reachable without horizontal scrolling. Disconnecting a live log viewer does
   not interrupt other viewers or searches.

### User Story 4 - Preview and apply release checks (Priority: P2)

As the operator I can compare the app's choice with Searcharr's before enabling grabs.
This catches mismatched titles that the app may otherwise approve.

**Independent test** Replay releases with a wrong year, conflicting episode name, valid
alternative and changing download queue. Compare preview, active results and export.

**Acceptance scenarios**

1. Given a dry run, when I force it twice with unchanged rules and profiles, each
   settled title is checked once. No grab or normal progress entry is made. Resetting
   the round permits another check.
2. Given a mismatched first pick and a clean second pick, when active mode confirms
   the target is unchanged, only the second is requested. If a download appeared or
   the file changed, neither is requested.
   If monitoring was turned off or the assigned quality profile changed during the
   search, I see the reason, no grab is sent and progress stays unchanged.
3. Given a lost response to a grab, when I inspect the results, the outcome is
   uncertain. Searcharr keeps the title blocked and does not try the next release.
4. Given an unreadable indexer list, when a run starts, it pauses with a reason and
   leaves search progress unchanged. A title-specific error delays that title alone.

### User Story 5 - Resolve blocked downloads (Priority: P2)

As the operator I can review a proposed import, see conflicts and confirm an import or
discard. These actions can move or remove files and require explicit intent.

**Independent test** Simulate an importable download, an unsafe proposal, a changed
target and a multi-episode download. Record every requested mutation.

**Acceptance scenarios**

1. Given several queue rows for a single download, when I open Imports, I see one
   download. If another app is unreadable the count shows it is incomplete.
2. Given a reviewed proposal, when its target changes before confirmation, no import
   is sent. A fresh approved proposal permits one import command and visible status tracking.
3. Given an import in progress or an unresolved submission, when I also try to discard
   the same download during the guard period, the conflict prevents removal.
4. Given a discard confirmation, when I cancel, nothing happens. When I confirm a valid
   discard, the whole download is removed with my chosen blocklist setting.
   Replaying either action after success sends no second mutation, even if the
   download still appears in the queue.
5. Given a lost discard reply, I see an uncertain outcome and a prompt to inspect the
   queue. For that instance and download, both actions are blocked at 599 seconds.
   At 600 seconds a new confirmation and fresh checks are required. Nothing retries
   automatically.

### Edge Cases

- Overnight quiet hours, daylight saving changes, restarts with pending work, partial
  sources, long-running release searches and edits during a run follow the
  [scheduling contract](contracts/scheduling.md).
- A lost or unreadable ordinary command reply after sending leaves the outcome
  unknown. A 2xx response with a complete JSON object but no command ID counts
  as triggered and expires without a block. Neither outcome requires polling.
- Namesakes, anime, multi-episode releases, unavailable metadata, and delayed queue
  updates follow the [checked search contract](contracts/checked-search.md).
- Before an active grab, recheck monitoring and the assigned quality profile ID,
  including the parent series for Sonarr. Record lost monitoring or a changed profile
  ID as `changed_meanwhile`. An inconclusive read is an error and prevents the grab.
- Stale proposals, uncertain commands, changed instances and queue limits follow the
  [imports contract](contracts/imports.md). No unattended import or discard is allowed.
  The ten-minute guard after a lost discard reply is process-local, like the import
  guard. Restart clears it.

## Requirements

### Functional Requirements

Each requirement is mandatory. The linked contracts define the detailed acceptance rules.

| ID | Story | Required behavior |
|---|---|---|
| FR-001 | US1 | Require a configured administrator password. Authenticate management access, throttle failed logins, enforce fixed session and remembered-login deadlines, support global sign-out, reject cross-site writes and keep credentials private. |
| FR-002 | US1 | Create, validate, edit, test, toggle and delete independent Sonarr and Radarr connections. Keep keys masked. Require a fresh key and same-library confirmation for a normalized URL change. Require a new connection for a different library or app type. Reject duplicate connections on create and edit. Show status, last contact, schedule and controls per instance. |
| FR-003 | US2 | Run missing and upgrade jobs independently. Share the rolling cap and start-to-start spacing across both jobs per instance, including forced runs. Enforce quiet hours, cancellation and per-run limits and support manual triggers. |
| FR-004 | US2 | Apply monitoring, availability, release age, ordering, grouping, source, score and deduplication rules. Honor prior searches, profile changes and retry periods. |
| FR-005 | US2 | Submit native searches in ordinary mode. Reconcile commands asynchronously and distinguish accepted, verified, failed and unknown outcomes. Persist the selected count before searching and preserve it during recovery. For a lost or unreadable reply after sending, retain the rate charge and apply the normal search block without resending the command. |
| FR-006 | US3 | Expose searchable history, per-title results, live and stored logs and resettable progress. Clear or expire records without losing pending verification or current preview progress. |
| FR-007 | US3 | Offer the same actions on desktop and mobile, accessible controls, local-time displays, help, validation feedback and explicit confirmation for destructive operations. |
| FR-008 | US4 | Offer off, dry-run and active modes per instance. Apply app-specific release checks, recheck the queue, file, monitoring and assigned quality profile before a grab, limit retries and record why each choice was made. |
| FR-009 | US4 | Compare picks, flag changed rules and profiles, filter by differences and current-round membership, reset previews independently and export all filtered candidates. |
| FR-010 | US5 | Group blocked downloads, report partial results, evaluate proposals and show specific reasons and links to the owning queue. |
| FR-011 | US5 | Require a single-use confirmation token and revalidate each action. Prevent duplicate and conflicting submissions and report import and discard outcomes without exposing upstream secrets. Require import evidence for the same download at or after command queue time before reporting success. Block both actions for ten minutes after a lost discard reply. |
| FR-012 | All | Retain settings, search progress, pauses, verdicts and history across restarts. On storage failure stop initiating mutations until safe recovery. |

### Key Entities

- **Instance** — one library of a fixed app type, its name, connection, scheduling and rule settings, health and preview round. The pair of app type and normalized URL must be unique across enabled and disabled connections.
- **Run and item** — one search pass and the individual targets, commands and results it produced.
- **Progress and pause** — separate records of a searched target and a temporary error delay.
- **Release decision** — a comparison of approved candidates, the app's pick and Searcharr's verdict.
- **Activity entry** — a time-stamped operational message, optionally tied to an instance.
- **Blocked download** — live queue records grouped with a proposed target and pending operator action.

## Success Criteria

### Measurable Outcomes

- **SC-001** Both simulated apps can be managed independently. No stored key appears
  in a browser response, log, export or redirect target across the acceptance suite.
- **SC-002** Every deterministic scheduling and selection fixture produces its expected
  targets and command counts. No cap is exceeded in competing runs.
- **SC-003** After restart and history clearing, submitted native search commands with
  stored IDs remain verifiable. Restart clears manual import tracking, confirmation
  tokens and both manual action guards.
  Page totals match filtered records. All primary workflows pass at 390 × 844 and 1280 × 800.
- **SC-004** Preview sends zero grabs. Active tests request exactly the expected
  releases, with zero grabs for stale targets. Exports have one row per candidate or
  one for a title with no candidates.
- **SC-005** Each valid import or discard confirmation produces exactly one upstream
  mutation in the duplicate-click test. Cancelled, stale, replayed and conflicting
  actions produce zero mutations. Read-only validation requests are permitted.

## Assumptions

One operator manages several Sonarr v4 and Radarr v6 instances. The initial installation
starts empty. Historical data transfer, multi-user permissions, direct media processing
and parallel active Searcharr servers are outside this baseline. The [plan](plan.md)
defines the cutover and [HTTP contract](contracts/http.md) defines the operator interface.
Use automated acceptance tests with synthetic libraries for every story.
