# Release selection

Keep upstream order. The first approved release is the app’s pick. Searcharr chooses the first passing release.

```mermaid
flowchart TD
    List([Interactive results]) --> More{More approved<br/>candidates?}
    More -->|Yes| Gate{Mapping and<br/>metadata valid?}
    Gate -->|No| Reject[Reject]
    Gate -->|Yes| Read{Parse and<br/>context ready?}
    Read -->|No| Err[Candidate<br/>error]
    Read -->|Yes| Pass{Title and file<br/>checks pass?}
    Pass -->|No| Reject
    Reject & Err --> More
    Pass -->|Yes| Pick([First pass])
    More -->|No| Reliable{Reliable miss?}
    Reliable -->|No| Pause([Error<br/>Pause target ↗])
    Reliable -->|Yes| Approved{Any<br/>approved?}
    Approved -->|No| Empty([no_results])
    Approved -->|Yes| Dirty([no_clean_hit])

    click Pause href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/retry-eligibility.md" "Retry eligibility" _blank
```

Require the correct target, quality and languages. Radarr checks titles and years. Sonarr checks series, episode and numbering, including conflicting evidence across releases before picking. Reject season packs and multi-episode releases. A later pass can resolve an earlier candidate error. A miss requires no unresolved read errors and a clear indexer health check after six seconds.

[Dry run](dry-run.md) continues scoring up to its limit after the pick. [Active search](active-search.md) rechecks the target before grabbing.

[All diagrams](README.md) · [Checked search contract](../contracts/checked-search.md#candidate-decisions)
