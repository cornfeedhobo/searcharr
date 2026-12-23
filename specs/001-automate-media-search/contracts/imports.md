# Manual imports

An operator can inspect downloads held by Sonarr or Radarr, compare the app's proposal with Searcharr's advice, and confirm one import or discard at a time. Only the remote app touches files. Searcharr never acts automatically on a verdict. All remote paths below are relative to the configured app's `/api/v3` base.

## Queue and counts

- Show each instance independently with its name, type, queue link and a UTC read time. Skip disabled instances while showing their disabled state. Isolate errors to the affected instance. Build queue links from the browser hostname, the app's HTTP(S) scheme, port and base path, then `/activity/queue`.
- On page load and reload, fetch `GET /queue` starting with page 1 and `pageSize=1000`. Set `includeUnknownMovieItems=true` for Radarr or `includeUnknownSeriesItems=true` for Sonarr. Stop at an empty page or when all `totalRecords` have arrived. Reject missing record lists and incomplete reads after 20 pages.
- Require an integer queue ID and a nonempty string `downloadId`. Include `trackedDownloadState=importBlocked`, plus `importPending` with `trackedDownloadStatus=warning`. Exclude delay-profile holds. Group by instance and download ID. Preserve first title/state, first available added time, client, movie and series IDs, maximum byte size, unique queue IDs in encounter order and sorted unique positive episode IDs. Deduplicate status messages in order, falling back to status titles for empty lists, then append unique error messages. Sort by oldest added time, missing or invalid times last, then title and download ID.
- Refresh navigation and dashboard counts immediately, every 60 seconds and after actions. Coalesce overlapping requests per enabled instance and cache counts for 50 seconds. Skip queue pagination only when `GET /queue/status` explicitly reports false for all of `errors`, `warnings`, `unknownErrors` and `unknownWarnings`. A missing flag requires the full list.
- On an empty list or zero count, check `GET /system/status`. If `startTime` is less than 120 seconds old, show starting and unknown count. A failed start-time probe alone leaves zero unchanged. Queue errors also yield unknown. Sum known counts, mark incomplete when any is unknown, and report the oldest check time. Show a positive total even when partial, explain partial results on the dashboard, hide a complete zero badge and show `?` for incomplete zero.

## Proposal and import lock

Read `GET /manualimport?downloadId=…&filterExistingFiles=true` without movie or series filters. Allow 120 seconds for the app to probe files. Limit this to two concurrent requests per app, including fresh action reads. A third may wait up to 120 seconds for a slot. Require an array. If empty, recheck the live queue to distinguish a vanished download from an empty proposal.

Show all files in answer order, including ignored files. Display relative path with full path available, target, quality, languages, release group, and objections. Use movie title and year or series and sorted season/episode codes. Show the download's size, age, client and queue messages. Treat remote text as untrusted plain text.

A video must have integer size at least 52,428,800 bytes, an extension from `.mkv .mp4 .avi .mov .m4v .ts .wmv` and no substring `sample` anywhere in the relative path, falling back to the full path. Compare case-insensitively and handle both path separators. Ignore all non-videos including their objections. Lock the whole import at the first failing check and show why.

1. Require at least one video.
2. Reject any video rejection, including an objection with no reason. Merge unique reasons.
3. Require positive integer movie IDs for Radarr. For Sonarr require a positive series ID, integer season (including zero) and at least one episode with every ID a positive integer.
4. Require positive integer `quality.quality.id` for every video. Booleans never qualify as integers.
5. Reject two videos targeting the same movie or overlapping episode IDs. Multiple episodes in one file are allowed.

Compute `proposal_key` as the first 16 lowercase hex characters of SHA-256 over compact UTF-8 JSON of lexicographically sorted video rows. Each row is `[path,movieId,seriesId,seasonNumber,sortedEpisodeIds,qualityId,revision.version,revision.real,revision.isRepack]`. Default absent numbers to zero except season to −1, path to an empty string, episode IDs to an empty list and repack to false. Preserve Unicode. This detects changes to the reviewed proposal. Always rebuild the payload from a fresh response.

## Advisory verdict

Use the instance's checked-search settings even when automatic checking is off. Evaluate the queue title against the proposed target even for locked imports. Require all videos to have complete targets and agree on one movie or one series with the union of proposed episodes. Without that agreement return `unknown` without additional reads. A failed required read or unreadable name yields `unknown` with a safe explanation. Stop at the first such failure.

- Read `GET /parse?title=…`. Require nonempty `parsedMovieInfo` or `parsedEpisodeInfo`. Read `GET /movie/{id}` for Radarr and apply checked movie rules without fallback release titles.
- For Sonarr read `GET /series/{id}`, then `GET /episode` with all `episodeIds` and `includeEpisodeFile=true`. Require every requested episode. Read `GET /history?downloadId=…&eventType=1`, accepting the first usable `data.publishedDate` on an actual `grabbed` or numeric 1 event. If unavailable, skip the early-publication check with a note distinguishing a failed history read from a missing date.
- Apply Sonarr's series mapping, year/country suffix, publication timing and existing-file rules per episode in season/episode order. Omit search-only pack, numbering, namesake and episode-title gates. Note unmapped titles and differences in season/episode sets or, failing those, absolute numbers. Skip number comparison for daily, full-season or incomplete numbering. Warn about uncovered queue episodes when both ID sets are known and the proposal omits some.
- For both apps downgrade an existing-release match to a note. Merge reasons and notes without duplicates in order, with a detail per reason. Return `foreign` for any remaining objection and `fits` otherwise. Advice and coverage warnings never change the import lock.

## Actions and race handling

Require authentication, same-origin protection and explicit confirmation. Accept
a download ID of 1–200 characters, its `confirmation_token` and either the proposal
key for import or the blocklist choice for discard. Never use a browser-supplied
path, queue ID, target or command body.

Issue an opaque, unpredictable token with each download reviewed via Searcharr's
`GET /api/imports`, even when a proposal is unavailable. Bind it to the instance ID,
configuration revision and download ID. Keep it in memory only, outside cached
queue snapshots. Never log it or send it upstream. Expire tokens at 600 elapsed
seconds from issuance. Invalidate them on committed instance changes and restart.
A new attempt requires a fresh review and explicit confirmation.

1. Capture the instance configuration revision before reading it. Reject unknown instances (404) and disabled instances (409). Allow at most one import or discard per instance/download from first read through submission. Reject concurrent actions and any action under a live discard guard immediately (409). Reject a stale or mismatched confirmation token with 409.
2. Read the whole unpaged `GET /queue/details` in one snapshot and require the download still to qualify. For import only, read a fresh proposal, require the same key, rerun all locks and require a nonempty full path on every video. A vanished download, changed proposal or new lock prevents submission.
3. Read `GET /command`. Inspect all `ManualImport` commands case-insensitively. Refuse if a queued or started command touches this download ID in `body.files`, or, for import, any proposed path. Check the import guard described below. Report conflicts as 409 and send no write on failed validation or failed prerequisite reads.
   Immediately before either write, atomically recheck the instance revision and
   token and consume the token under exclusive access. Invalidate any other
   outstanding tokens for the same instance and download. A reused, expired or
   invalidated token returns 409 even if the queue still looks unchanged. Never
   restore a consumed token. The lost-reply guards apply independently of tokens.
4. **Import** confirmation names the download, target, file movement, foreign reasons/details and uncovered episodes. Send one `POST /command` with a 30-second timeout, `name=ManualImport`, `importMode=auto` and all videos in response order. Each file carries path, folderName, complete quality, languages (default []), releaseGroup, indexerFlags (default 0), downloadId and either movieId or seriesId, episodeIds and releaseType (default `unknown`). The app may move or copy files.
5. **Discard** remains available without a usable proposal. Warn that this removes the download and files from the client. Default blocklisting on. For app-grabbed downloads this can mark failure, blocklist and trigger a new search according to app settings. Manually added downloads are only removed. Send exactly one `DELETE /queue/{firstFreshQueueId}` with `removeFromClient=true`, `blocklist` as chosen, `skipRedownload=false` and `changeCategory=false`. Upstream 404 means already handled (409). Never automatically retry writes.

## Discard outcomes

A confirmed successful DELETE completes the discard. A proven non-send or 3xx/4xx is
a refusal. Preserve the special 404 handling above. If the response is lost after
possible delivery, times out after sending or returns a 5xx, report `uncertain` and
prompt the operator to inspect the owning queue. Never retry the DELETE.

Before releasing exclusive access, block **both** actions for that instance ID and
download ID for 600 elapsed seconds from detection. Unlike an uncertain import,
a new command cannot release this guard early. Edits, toggles and queue changes
also leave it intact. At expiry require a new review, token, confirmation and all fresh checks.
Expiry alone starts no work. A browser that loses Searcharr's reply must warn that
removal may still be in progress.

## Import outcomes

An integer command ID yields `sent`. Record the command against the instance, type and URL. A provable failure to connect or an HTTP 3xx/4xx is a refusal. A lost response after sending, read timeout, 5xx, missing valid command ID or configuration change during submission yields `uncertain` with no trackable ID. Warn the user to inspect the queue. Guard both actions for that app/download for 600 seconds or until a matching manual import ID appears that was absent before submission. Then reapply the running-command check. Old commands, temporary queue disappearance and edits never clear a guard for the same app.

Poll only commands Searcharr submitted to this instance. Reject unknown IDs locally with 404 before querying the app. Use `GET /command/{id}` and the following mapping.

| Remote evidence | Searcharr state |
| --- | --- |
| Queued or started | `running` |
| Failed, aborted or cancelled | `failed` with distinct guidance |
| Orphaned, remote 404 or unexpected status | `unknown` |
| Completed, unstable app lifetime or missing times | `unknown` |
| Completed, stable lifetime, any queue record remains in any state | `confirming` for the first 100 seconds after submission, then `unconfirmed` with a partial-import warning for Sonarr |
| Completed, stable lifetime, queue clear and a matching import event present | `imported` |
| Completed, stable lifetime, queue clear and no matching import event | `unknown` |

For completed commands, require the same `/system/status` start time before and after evidence reads, strictly earlier than command `queued`. Read unpaged `/queue/details` and, only if clear, `/history?downloadId=…&eventType=3`. The app may ignore filters. Require at least one history record that meets all three conditions.

- `eventType` is `downloadFolderImported` or numeric `3`.
- `downloadId` exactly matches the download submitted with this command.
- The event has a valid timestamp at or after the command’s upstream `queued` time. Compare both as UTC instants.

Ignore older, unrelated or malformed records. If none qualify, return `unknown`. Failed evidence requests cannot establish success. A disconnected download client may temporarily hide a partial import even with these checks.

Poll every 3 seconds while running or confirming for a hard 120 seconds after the initial answer, including request and body reads. Retry transient poll errors within budget. Stop on local 404/409 with guidance to inspect the app. At deadline show still running or unconfirmed according to last state. A lost browser response must warn that an import may still run. Disable both actions while busy. Refresh counts before the list after an action.

## Cache, UI and privacy boundaries

- Keep queue snapshots, proposals and series in memory for up to 60 seconds per app. Never cache proposal failures. A list refresh invalidates counts. An action invalidates count, queue and affected proposal. An instance edit, toggle or deletion invalidates caches and tracked commands. Prevent older in-flight responses from repopulating invalidated caches or overwriting newer results.
- Preserve the single-process tracking model. Expire old command registrations on insert after 24 hours. Searcharr restart clears tracking, confirmation tokens and both import and discard guards. Keep PostgreSQL activity entries for actions and log a final polled result only once. Exclude raw queues, proposals, command bodies, remote exceptions/messages, API keys and history data from persistent logs. Never expose remote error bodies, indexer links or keys. Use fixed errors for timeouts (504), connection or capacity failures (503) and malformed responses, redirects or upstream authorization errors (502).
- Load proposals in display order, two at a time per page across reloads. Keep prior cards on a failed reload. Ignore stale responses, remove cards whose proposal returns 409 and stop starting new reads after navigation. Display the lock reason, verdict, notes and details separately. Highlight discard for foreign verdicts. Refreshes must never auto-confirm actions.

## Acceptance scenarios

| ID | Given and when | Required result |
| --- | --- | --- |
| IMP-01 | Two Sonarr episode rows share a download, another row is a delay hold and Radarr times out | One download, maximum size once, partial total of one, isolated Radarr error |
| IMP-02 | All four status flags are false and the app started 90 seconds ago | No queue pagination, unknown count and starting notice |
| IMP-03 | Valid 50 MiB video plus rejected sample, then another video targets the same episode | First proposal permits import, second locks it. Reordering leaves the key unchanged |
| IMP-04 | A valid proposal maps to a foreign title or omits a queued episode | Operator sees the warning on the card and confirmation. Cancellation sends no write |
| IMP-05 | The path, revision, target or quality changes after review, or the app adds a rejection | Reject the stale or locked proposal before POST even if the key still matches |
| IMP-06 | A discard overlaps import, the instance changes before submission or a matching command is queued | Reject the conflicting write. A clean discard uses one freshly resolved queue ID for all episodes |
| IMP-07 | POST times out after sending and only an old completed import is visible | Return uncertain, block both actions with fresh tokens through second 599 and recheck at second 600. Never resubmit automatically |
| IMP-08 | Completed command still has a queue row at seconds 99 and 100 | Confirming then unconfirmed. Stable lifetime plus empty queue and a matching import event is required for success |
| IMP-09 | Restart the app between evidence reads or return only a grabbed event. Separately test [history matching](#history-matching) | Return unknown on restart or a grabbed event alone. Do not leak history secrets or log duplicate terminal results |
| IMP-10 | A third proposal starts during a reload, then the operator leaves | At most two requests per app, no stale UI changes and no further queued page requests |
| IMP-11 | Record a DELETE and drop its reply. Keep the download visible. Try both actions at 599 seconds with fresh tokens, then advance to 600 | One DELETE, uncertain warning and two 409s. Another download remains usable. No automatic write on expiry. With fresh confirmation, a vanished download still blocks submission and a valid one allows one request |
| IMP-12 | During the discard guard, change the URL with confirmation, observe a new completed import and refresh the queue. Separately restart Searcharr | Edits, commands and refreshes leave the guard intact. Restart clears it. Confirmation and live checks are still mandatory |
| IMP-13 | For import and discard separately, review a download in two tabs. Accept a write from the first tab and release exclusive access. Leave queue and command reads unchanged. Replay the first token and try the second | First call sends one mutation. Both later calls return 409 and send none. Also reject mismatched, expired, pre-edit and pre-restart tokens. A fresh token cannot bypass a live guard |

### History matching

For IMP-09, use a completed command, stable app lifetime and an empty queue.
Queue the command for download `A` at `12:00:00Z`. Use the same date for all events.

| Returned history | Expected state |
|---|---|
| Import for `A` at `12:00:01Z` | imported |
| Import for `A` at `13:00:00+01:00` | imported |
| Import for `A` at `11:59:59Z` | unknown |
| Import for `B` at `12:00:01Z` | unknown |
| Import without a download ID at `12:00:01Z` | unknown |
| Import for `A` with missing or invalid timestamp | unknown |
| Unrelated records followed by a matching import for `A` | imported |

### Reference fixtures

Reference fixtures and tests in Missingarr 0.13.0 are `tests/imports_fake_arr.py`, `tests/test_h1_imports_entries.py`, `tests/test_h2_import_check.py`, `tests/test_h3_imports_service.py`, `tests/test_h4_imports_api.py` and `tests/test_h5_imports_page.py`. Exercise writes against the stand-in with a controlled clock and inspect request counts, fields, timing and log redaction.
