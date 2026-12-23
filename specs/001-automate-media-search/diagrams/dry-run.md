# Dry run

Preview uses real indexers. It sends no grabs, reads no download queue and leaves ordinary search progress unchanged.

```mermaid
flowchart TD
    Key([Title in current round]) --> Pause{Error pause active?}
    Pause -->|Yes| Skip([Skip title])
    Pause -->|No| Seen{Already settled with<br/>same rules and profile? ↗}
    Seen -->|Yes| Skip
    Seen -->|No| Query[Look up releases]
    Query --> Evaluate[Check approved releases<br/>up to the preview limit ↗]
    Evaluate --> Result{Selection result?}
    Result -->|Passing release| Compare[Compare first passing pick<br/>with first approved pick]
    Compare --> Pick[Record would_grab]
    Result -->|Reliable miss| Miss[Record no_results<br/>or no_clean_hit]
    Result -->|Inconclusive| Error([Pause target ↗<br/>Leave round entry unsettled])
    Pick & Miss --> Saved([Save comparison in original round])

    click Error href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/retry-eligibility.md" "Retry eligibility" _blank
    click Seen href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/retry-eligibility.md" "Retry eligibility" _blank
    click Evaluate href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/release-selection.md" "Release selection" _blank
```

Use [release selection](release-selection.md) for each title. Continue evaluating after the first passing pick. Even force respects settled results. Entering dry run or resetting the preview starts a new round. A changed profile or rule set permits another check.

The current-round filter includes each instance’s current preview round and all active decisions. Turn it off to include older previews. The same filters apply to CSV.

[All diagrams](README.md) · [Checked search contract](../contracts/checked-search.md#outcomes-and-persistence)
