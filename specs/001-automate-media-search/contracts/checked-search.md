# Checked searches and the pre-filter

An operator can compare Searcharr’s decision with the first release approved by Sonarr or Radarr, then let Searcharr request the first passing release. A grab is a download request. It gives no assurance that the download completes or imports correctly. Interactive grabs can bypass upstream manual review. Explain this risk in the instance form, recommend a dry run, and advise disabling upstream *Redownload Failed from Interactive Search* to avoid competing retries. Never change upstream settings.

## Modes and configuration

| Instance mode | Search and side effects |
|---|---|
| `off` (default) | Use the ordinary command path. Ignore checked-search pauses. |
| `dry_run` | Query real indexers. Evaluate the first N approved releases per title, including those after the first passing release. Record comparisons and run summaries. No grabs, queue checks, per-item history or changes to the searched cache. |
| `active` | Evaluate in upstream order until the first pass. Attempt at most one grab. No dry-run release limit. |

Both checked modes apply to missing and upgrade runs. Require Sonarr `missing_mode=episode` on create and update, including when an update omits the stored checked mode. Process single episodes for upgrades too. Omitted settings objects on update retain their value. Reject out-of-range saves. When reading stored settings, ignore unknown keys and default missing or invalid fields independently.

| Setting | Default | Inclusive range |
|---|---:|---:|
| `release_timeout_seconds` | 120 | 10–600 |
| `time_budget_minutes` | 25 | 1–1440 |
| `dry_run_max_releases` | 100 | 1–1000 |
| `search_again_after_days` | 7 | 1–365 |
| Radarr `year_tolerance` | 1 | 0–10 |
| Radarr `prefix_min_length` | 6 | 1–50 |
| Radarr `word_min_core_words` | 2 | 1–10 |
| Sonarr `suffix_year_tolerance` | 1 | 0–10 |
| Sonarr `reject_days_before_air` | 365 | 0–36500 |
| Sonarr `note_days_before_air` | 14 | 0–36500 |

All rule switches below default to true. Sonarr `country_codes` defaults to `AU US UK GB DE CO CA NZ FR ES IT NL SE DK NO JP KR MX BR AR IN IL`. Accept a list or text split on commas, semicolons or whitespace. Trim, uppercase, drop blanks, deduplicate in order and require two or three ASCII letters. Null means an empty list.

## Run sequence

All upstream routes below use the instance base URL plus `/api/v3`.

1. Snapshot settings and round at run start. Before collecting titles, read `GET /indexer`. If unavailable, malformed, or any automatic and interactive search switches differ, warn with the cause, finish successfully with a pause note, leave last sync unchanged and search nothing.
2. Apply the ordinary selection rules. Exclude paused keys before counting the per-run limit, including forced runs. In active mode also exclude downloading IDs from `GET /queue/details`. Ignore unassigned entries, statuses `delay`, `downloadClientUnavailable`, `fallback`, and tracked download states `failed`, `failedPending`. If the bulk queue read fails, warn and rely on individual checks. Report skipped counts.
3. Commit the [selected count](scheduling.md#history-verification-and-recovery) before processing titles. Process one title at a time. Count profile reads and selection against the monotonic time budget. Stop starting titles on expiry, rate cap, cancellation or database failure. Finish a title already in progress on budget expiry.
4. Load `/movie/{id}` or `/episode/{id}` and its `/series/{id}`. Record file presence and file ID, profile ID and tags. For active mode capture `monitored` and `qualityProfileId` on the movie, or `monitored` on both episode and series and `qualityProfileId` on the series. Require booleans and a positive integer profile ID. An unmonitored target yields `changed_meanwhile`. Prefer the loaded profile fingerprint over the candidate’s. In active mode now check `/queue/details?movieId=…` or `?episodeIds=…`. A current download yields `changed_meanwhile` before searching. Failed reads yield `error`.
5. Immediately before the release search, apply the [shared instance spacing and rate reservation](scheduling.md#scheduling-and-control). Interrupt the wait if the job is cancelled or storage becomes unavailable. Return the slot on a proven non-send or explicit 3xx/4xx refusal. Keep it on an ambiguous response. A subsequent grab uses no additional slot or delay. Query `GET /release` by `movieId` or singular `episodeId`, with the release timeout. Preserve upstream order and only accept boolean `approved=true`. Flag the first as `arr_choice`. Mark unexamined approved candidates `unchecked`. Apply the gates and rules below. A candidate passes only with zero rejection reasons. Preserve all applicable reasons and advisory notes. Mark the first pass `chosen`.
6. If no candidate passes and a required parse or context read failed, record `error`. Otherwise before declaring a miss, wait six cancellable seconds and read `/health`. For `IndexerStatusCheck` or `IndexerLongTermStatusCheck`, reread `/indexer`. Ignore only failures exclusively naming indexers definitively excluded by disabled interactive search or non-overlapping tags. Untagged indexers and unknown title tags count as eligible. Treat unresolved names, unparseable warnings and unreadable required lists as errors. For zero approved releases, report whether the list was empty or show total returned and top three rejection reasons counted once per release.
7. For an active pick, check the filtered queue again. Reload the movie or both the episode and its parent series without cached data. A new download, change in file presence or ID, lost monitoring or a different assigned profile ID yields `changed_meanwhile`. Record the specific reason and leave search progress unchanged. Failed reads, missing or malformed required safety fields or an inconclusive target match at either check yield `error`. Neither outcome permits a grab. Check cancellation after searching, before each parse, before the final reads and immediately before sending. A cancellation must prevent any subsequent grab.
8. Send `POST /release` using the release timeout, with the selected GUID, indexer ID, `shouldOverride=true`, original quality and languages, and explicit `movieId` or `seriesId` plus `episodeIds=[target ID]`. Never retry the POST or fall through to a second pick. Upstream changes between the last read and the POST remain possible.

## Candidate decisions

First require the exact mapped movie ID or matching series ID and target episode in `mappedEpisodeInfo`, a quality object and a languages array. Reject failures as `not mapped to this title`. Next reject `fullSeason` as `season pack` and multiple distinct episode IDs as `multi-episode release`. Stop at the first gate failure. For remaining candidates call `GET /parse?title=…`. A failed parse or required context lookup marks that candidate `error` with `parse error`. A later passing candidate may still win. A successful but empty parse permits normal rule evaluation.

**Shared normalization.** Compact a name by Unicode NFKD decomposition, dropping non-ASCII characters, lowercasing, replacing ampersands with “and” and retaining only ASCII letters and digits. Generate nonempty variants with and without first transliterating ä/ö/ü/ß to ae/oe/ue/ss (including Ä/Ö/Ü), and with both “and” and “und” for ampersands. Word matching uses transliteration, “und” as a separate word and splits on non-alphanumerics.

With `skip_existing_file`, reject `existing file` for equal nonempty compact release and file names. Compare scene name, relative path basename and, for movies, original file path basename. Handle either slash and strip a final 2–4 character alphanumeric extension from paths.

### Radarr

- Compare the parsed year with primary and secondary movie years and, when `count_release_dates`, cinema, digital and physical years. Reject `year` outside all tolerances. If both movie years are absent, accept only undated releases for this test. An absent release year otherwise passes the year test.
- With `veto_other_movie`, reject `other movie` when a dated release parses to a different movie ID.
- Exact means the parsed movie ID matches or a parsed movie title shares a variant with the movie title, original or alternate title. Use release `movieTitles` when parsed titles are empty. With `no_year_needs_exact`, undated nonexact candidates fail as `title without year`.
- Otherwise require exact or one enabled loose match, else reject `title`. For `prefix_match`, either variant starts with the other and both meet the minimum length. For `word_match`, all tokens of one movie name must occur across the parsed titles. That name must contain the minimum core words after excluding `the a an der die das and und of le la les el il`.

### Sonarr

1. With `veto_other_series`, a parsed series ID differing from the target fails as `other series`.
2. With `check_suffix`, read at most one year (1800–2099) and one configured country from the end of the parsed series name in either order, preserving the first word. Reject `year suffix` outside tolerance when the series year is known and `country suffix` absent from the endings of all target names and aliases.
3. If both timestamps exist, subtract publication from UTC air time. Reject `published too early` strictly above the rejection threshold. Otherwise note positive whole days when the interval reaches the note threshold. Apply the shared existing-file rule.
4. With `veto_namesake`, inspect an unmapped, nonempty parsed series name with no parsed year and no suffix. Match variants against other series titles and aliases with and without their suffix. For this index only, strip a country if bracketed or uppercase and a year if bracketed or within one year of the series year. Reject `other series by name` unless the target year appears as a separate word in the release and no namesake shares that year. Load `/series` lazily with 120-second timeout. Reuse for 24 hours per instance, configuration revision and country list. Cache read failures for the run only.
5. With `check_episode_title`, compare meaningful titles using the scoring rules below. Read `/episode?seriesId=…` only when needed, once per series per run, including failures. Wrong episode yields `other episode by title`. No matching episode yields only the note `episode title fits no episode`.
6. With both `check_episode_title` and `untitled_after_other_episode`, check the full in-limit list of gate-passing releases for wrong episode titles **before selecting**. Reject an untitled release as `episode numbering in doubt` when its nonempty set of language names excluding “Unknown” is a subset of any one wrong episode’s languages. Never pool languages across releases. If the episode list fails, titled candidates requiring it get parse errors and supply no language evidence.

### Episode scoring

- Locate the first delimited, case-insensitive SxxEyy (1–4 digits each, optional space, dot, underscore or hyphen separator, including further episode numbers such as E01E02 and E01-02). Without this marker skip both episode rules. Tokenize the tail on spaces, dots, underscores, brackets, parentheses and plus signs. Stop at a stop token or a 3–4 digit resolution ending in p/i, including matches before a hyphen. Without a stop, remove the final hyphenated group. To confirm an empty or generic title, scan again to a hard token or resolution, skipping soft stops and tags. Any remaining meaningful word protects titles such as “Spanish Fry” from the untitled rule.
- Transliterate, delete apostrophes (straight, curly, grave and acute), apply ASCII normalization and split with “and” for ampersands. A generic title contains no alphabetic words or only placeholders among alphabetic words. Keep alphabetic words of at least two characters excluding stop words and placeholders. Drop words matching a retained series word of length ≥4, also when removing one final character makes them match. Skip comparison below two release words or for a generic target.
- Words match exactly or, for two words each ≥5 characters, at a Python SequenceMatcher ratio ≥0.85. Weighted coverage of A in B is the share of A’s total word weight with a match in B, zero for empty A. Each word weighs `ln((episode_count + 1)/(df + 0.5))` where df counts episode titles containing that exact word, falling back to the sum of matching words’ counts for unseen words.
- Accept the target if either directional weighted coverage reaches 0.5 or either concatenated normalized title excluding placeholders contains the other and both have ≥8 characters. Otherwise consider other episodes with ≥0.99 weighted coverage in the release. Among them prefer the most distinct specific words matched, then most distinct words matched, breaking ties by input order. Specific words have ≥4 letters and match words in at most two episode titles.
- Reject only if the best has a specific word, has two distinct matches or a specific word ≥6 letters, and the union of matches from qualifying episodes explains ≥50% of release words unweighted. If weak or unmatched, also test each split at a hyphen between letters with ≥2 real words per half. Reject when one half clearly names another episode and neither fits the target. A weak match alone passes without a note.

<details>
<summary>Episode token sets (case insensitive)</summary>

**Stop tokens**

`4k uhd sd web webdl web-dl webrip web-rip webhd hdtv pdtv sdtv dsr dsrip satrip dvb dvbrip bluray blu-ray bdrip brrip bdremux remux dvdrip dvd dvd5 dvd9 dvdr hdrip tvrip vhsrip german deutsch ger eng english multi multi3 dual dl dubbed subbed nordic italian ita french truefrench vostfr vf vff vfq spanish esp spa castellano latino polish pl russian rus turkish tur dutch swedish danish norwegian finnish japanese jap korean kor chinese chs cht hindi arabic portuguese por en-gr proper repack rerip real internal readnfo limited uncut uncensored extended complete dc ws hdr hdr10 hdr10plus dv dovi sdr 10bit 8bit hevc avc x264 x265 h264 h265 xvid divx aac aac2 ac3 dd dd2 dd5 ddp ddp2 ddp5 eac3 dts atmos truehd flac opus mp3 amzn nf dsnp atvp hmax hulu pcok pmtp itv itvx iplayer rte stan crav roku tubi joyn rtlplus tvnow ard zdf arte mdr ndr wdr swr mtod tving wavve viu wetv funi adn`

**Hard tokens**

`4k uhd webdl web-dl webrip web-rip webhd hdtv pdtv sdtv dsrip satrip dvbrip bluray blu-ray bdrip brrip bdremux remux dvdrip dvd5 dvd9 dvdr hdrip tvrip vhsrip hevc avc x264 x265 h264 h265 xvid divx`

**Tags**

`doku docu anime ml fs dtsma disneyhd netflixhd amazonhd hdtvrip`

**Stop words**

`the a an of and or in on at to for is it its with from by as der das den dem des ein eine einer eines und im zum zur von vom mit auf fuer ist le la les el il du un une et`

**Placeholders**

`episode episodes ep folge teil part chapter kapitel episodio capitulo afl aflevering avsnitt jakso odcinek bolum tba tbd unknown untitled final finale`

</details>

## Outcomes and persistence

Write the decision, pause change, and applicable active-mode history item and cache changes in one PostgreSQL transaction per completed title. Settle history immediately without command verification. On a write failure, stop the run and report it. Preserve confirmed or possible grabs for reconciliation and block repeat submission while recovering. The remote POST cannot share the database transaction.

| Outcome | Condition | Active history item | Cache action |
|---|---|---|---|
| `would_grab` | Dry-run pick | — | None |
| `grabbed` | POST accepted | `grabbed` | Set grab time |
| `grab_uncertain` | Read timeout, lost reply, 5xx or unreadable answer | `failed` | Set grab time, advise checking queue |
| `grab_failed` | Connection never established or 3xx/4xx | `failed` | Error pause only |
| `error` | Read failure, unresolved parse failure or unreliable miss | `failed` | Error pause only |
| `changed_meanwhile` | Download queued, file changed, monitoring off or profile reassigned | None | None |
| `no_results` | No approved releases, health clear | `no_hit` | Set empty-search time in active mode |
| `no_clean_hit` | Approved candidates checked, none passed, health clear | `no_hit` | Ordinary retry in active mode |

- **Keys.** Scope `mov:<id>`, `ep:<id>` and `upg:<id>` to the instance. A confirmed or uncertain Sonarr upgrade also holds `upg:sea-hold:<series>:<season>` when known, so ordinary season commands respect it. For wanted/cutoff lists a grab blocks for `search_again_after_days` even with a shorter retry interval. For monitored upgrade lists use ordinary retry. Empty searches expire at the earlier of positive retry and the day limit on all lists. Apply configured profile-change invalidation.
- **Error pauses.** Persist 6, then 12, then 24 hours per further failure for the same key. Restart at six hours if the previous pause ended at least a day ago. Clear on any other outcome or searched-cache reset. The pause consumes no cache entry or dry-run completion.
- **Rounds.** Increment the instance round on entering dry run and on explicit reset. Store its start time and keep in-flight results in their original round. Dry runs ignore the searched cache. Skip successful checks in the same round with the same key, profile and settings fingerprints even during forced runs. An unknown current profile counts as unchanged. Dry runs always honor profile changes. A settings fingerprint is the first 16 hex characters of SHA-256 over compact sorted-key JSON of the applicable app’s rules, shared file switch and dry-run release limit, with sorted country codes for Sonarr. Exclude timeout, budget and retry days. Retain current-round rows through history expiration.
- **Evidence.** Keep timestamp, instance, run, skill, mode, target ID, key, title, round, profile ID, fingerprints, outcome, diagnostic, first approved title, chosen release and ordered candidates. Candidate fields are title, indexer name, score, byte size, quality name, verdict, reasons, notes, chosen and upstream-choice flags. Never retain GUIDs, URLs, headers, raw responses, target mappings, quality objects or languages in logs, exports or persisted results.
- **Review.** Support instance, mode, outcome, literal title/instance search, differences only and current round filters. A difference requires an upstream choice and a missing or differently titled pick. Current round includes all active rows. Sort newest first with descending ID as tie-breaker. Mark changed settings and changed or removed profiles when a comparison is available. Stream filtered CSV from one consistent snapshot, one row per candidate or one diagnostic row if empty. Escape spreadsheet formula prefixes and release the snapshot on cancellation.

## Acceptance scenarios

Exercise these against simulated upstream APIs, a controllable clock and PostgreSQL. Test references refer to the Missingarr 0.13.0 source tree.

| ID | Given and action | Required result | Reference under `tests/` |
|---|---|---|---|
| CHK-01 | Enable checked Sonarr with season mode, or save an out-of-range setting | Reject before saving. An omitted mode on update preserves the existing constraint. | `test_g4_models.py`, `test_g4_api.py`, `test_g1_settings.py` |
| CHK-02 | One indexer has mismatched search flags, even with no wanted titles | Pause before collecting titles. No indexer search, cache entry or last-sync change. | `test_g3_runner.py` |
| CHK-03 | Dry run with limit two, first rejected, second passes, third eligible | Mark the third unchecked, show a difference, issue no POST. Force skips this key until reset or fingerprint change. | `test_g3_runner.py`, `test_g2_log.py` |
| CHK-04 | Radarr parses a dated release to a different movie outside year tolerance, with an exact title | Record both year and other-movie rejections. A yearless prefix-only match fails separately. | `test_g1_radarr_rules.py`, `test_g1_normalize.py` |
| CHK-05 | Sonarr has “Some Show (2020)” and “Some Show (2026)”. An unmapped yearless “Some Show” is returned for the latter | Reject by name. A standalone unique target year in the release removes this veto. | `test_i1_namesake.py`, `test_i4_runner_context.py` |
| CHK-06 | An untitled English release precedes a wrong English episode and an untitled German release | Reject the first two and choose German. Unknown language alone provides no rejection evidence. | `test_i2_episode_titles.py`, `test_i3_numbering.py` |
| CHK-07 | A title enters the queue, its file changes or cancellation arrives during final reads | Send no grab. A detected change creates only a decision row. A failed read creates an error pause. | `test_g3_runner.py` |
| CHK-08 | Simulate 400, then independently simulate lost POST reply with two passing candidates | Attempt only the first in each case. A 400 creates a pause. A lost reply creates a grab hold and failed history item. | `test_g3_runner.py`, `test_g2_history.py` |
| CHK-09 | Empty result with a relevant blocked indexer, then a healthy empty search after pause expiry | First creates an error pause. Second records no results and expires by day limit even with retry zero. | `test_g3_runner.py`, `test_f8_no_approved.py` |
| CHK-10 | Reset a dry run while processing a title and exporting filtered CSV | Old result remains in the old round. Export preserves its snapshot without duplicate rows or leaked secrets. | `test_g2_instances.py`, `test_g2_log.py`, `test_g4_api.py` |
| CHK-11 | After release lookup independently unmonitor the movie, episode or parent series, or change the movie or series profile ID. Hold queue and file constant | Each change gives a specific `changed_meanwhile` reason, zero grabs and unchanged progress. Omit a required flag or profile ID for `error` with a pause and zero grabs. An unchanged passing target permits one grab. | Searcharr FR-008 |

The optional historical Radarr corpus used by `test_g1_corpus.py` is absent from the repository. Keep the synthetic scenarios independently runnable.
