# Upgrades

Use the monitored library by default. With both sources enabled, evaluate each independently and warn if one fails.

```mermaid
flowchart TD
    Sources([Requested sources]) --> Cutoff[Cutoff list if enabled]
    Sources --> Library[Monitored library if enabled]
    Cutoff --> Wanted[Monitored entries<br/>Radarr requires a file]
    Library --> App{App?}
    App -->|Radarr| Movies[Monitored movies<br/>with IDs and files]
    App -->|Sonarr| Profiles[Require fresh profiles<br/>and upgrades allowed]
    Profiles --> Scores[Monitored episodes with files<br/>and scores below cutoff]
    Scores --> Rank[Lowest scores first]
    Wanted & Movies & Rank --> Usable{Any source usable?}
    Usable -->|No| Error([Run error])
    Usable -->|Yes| Filter[Exclude blocked targets ↗]
    Filter --> Both{Both sources requested?}
    Both -->|Yes| Merge[Take up to N from each<br/>Cutoff first, deduplicate and shuffle]
    Merge --> Limit
    Both -->|No| Limit[Keep up to N targets]
    Limit --> Scope{Ordinary Sonarr with<br/>known series and season?}
    Scope -->|Yes| Season([Season command ↗])
    Scope -->|No| Single([Individual movie or episode])

    click Filter href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/retry-eligibility.md" "Retry eligibility" _blank
    click Season href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/ordinary-search.md" "Ordinary search" _blank
```

N is the per-run upgrade limit. A usable source can yield zero candidates. [Retry checks](retry-eligibility.md) include episode and season blocks across mode changes. A checked Sonarr upgrade grab can hold a later season command without blocking other checked episodes.

[All diagrams](README.md) · [Scheduling contract](../contracts/scheduling.md#upgrades)
