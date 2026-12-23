# Retry eligibility

Check each target within its own instance. A positive decision still requires capacity and the safety checks in the [search run](search-run.md).

```mermaid
flowchart TD
    Target([Candidate]) --> Pause{Checked mode<br/>and paused?}
    Pause -->|Yes| Wait([Wait for expiry])
    Pause -->|No| Dry{Dry run? ↗}
    Dry -->|Yes| Round{Already settled<br/>this round?}
    Round -->|Yes| Skip([Skip even on force])
    Round -->|No| Allow([Eligible ↗])
    Dry -->|No| Block{Block applies?}
    Block -->|No| Allow
    Block -->|Yes| Kind{Which retry rule?}
    Kind -->|Grab hold| Days[Grab deadline<br/>Default 7 days ↗]
    Kind -->|No results| Earlier[Earlier active<br/>deadline ↗]
    Kind -->|Ordinary| Force{Forced?}
    Force -->|Yes| Allow
    Force -->|No| Hours[Retry hours<br/>Zero never expires]
    Days & Earlier & Hours --> Due{Due?}
    Due -->|Yes| Allow
    Due -->|No| Hold([Keep block])

    click Dry href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/dry-run.md" "Dry run" _blank
    click Days href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/grab-result.md" "Grab result" _blank
    click Earlier href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/active-search.md" "Active search" _blank
    click Allow href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/search-run.md" "Search run" _blank
```

Dry runs match the target, rules and profile within the current round. The grab hold applies to missing and cutoff lists. An empty checked search uses the earlier of the day limit and a positive retry interval.

An ordinary block can also end on reset or a qualifying profile change. An unknown profile preserves the block. A prior season or series search covers an episode only if its air date was unknown or its release delay had already elapsed.

Checked errors pause a target for 6, then 12, then 24 hours. Ordinary mode ignores those pauses. Grabs from monitored upgrade lists use ordinary retry rules.

[All diagrams](README.md) · [Scheduling contract](../contracts/scheduling.md#retry-and-profile-rules)
