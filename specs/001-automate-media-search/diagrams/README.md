# Searcharr decision trees

Start with [Search run](search-run.md) for automation or [Manual actions](manual-actions.md) for a blocked download.
Each diagram covers one part of the [feature specification](../spec.md).

Select a node marked ↗ to open the related diagram on GitHub’s `main` branch. If your viewer disables links in diagrams, use the table below.

| Workflow | Diagrams |
|---|---|
| Configure a library | [Connection changes](connection-changes.md) |
| Start a job | [Search run](search-run.md) |
| Choose targets | [Missing media](missing-media.md) · [Upgrades](upgrades.md) · [Retry eligibility](retry-eligibility.md) |
| Delegate to Sonarr or Radarr | [Ordinary search](ordinary-search.md) → [Command verification](command-verification.md) |
| Preview release checks | [Dry run](dry-run.md) → [Release selection](release-selection.md) |
| Request a release | [Active search](active-search.md) → [Release selection](release-selection.md) → [Grab result](grab-result.md) |
| Import a blocked download | [Manual actions](manual-actions.md) → [Import](import.md) → [Import verification](import-verification.md) |
| Remove a blocked download | [Manual actions](manual-actions.md) → [Discard](discard.md) |

## Lost replies

| Attempt | What protects against a duplicate? |
|---|---|
| [Ordinary search](ordinary-search.md) | Keep the rate charge and normal search block. Force can bypass the block. |
| [Grab](grab-result.md) | Keep the grab hold. Never try the next release after sending. |
| [Import](import.md) | Block both actions for 600 seconds or until a new matching import appears. Recheck running commands. |
| [Discard](discard.md) | Block both actions for the full 600 seconds. Require fresh confirmation and checks. |

Each reviewed download has a single-use confirmation token. A new token cannot bypass a guard. Restart clears tokens and both manual action guards. Committed search blocks and submitted native command IDs survive.
