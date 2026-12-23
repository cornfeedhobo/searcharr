# Missing media

Scan monitored wanted items in the configured order. Skipped titles leave room for later candidates.

```mermaid
flowchart TD
    Item([Wanted item]) --> Empty{Monitored and<br/>missing a file?}
    Empty -->|No| Skip([Skip title])
    Empty -->|Yes| Unavailable{Dated movie<br/>unavailable?}
    Unavailable -->|Yes| Skip
    Unavailable -->|No| Delay{Delay still<br/>applies?}
    Delay -->|Yes| Wait([Wait for release delay])
    Delay -->|No| Retry{Retry allowed? ↗}
    Retry -->|No| Skip
    Retry -->|Yes| App{App?}
    App -->|Radarr| Movie([Movie])
    App -->|Sonarr| Group{Search scope?}
    Group -->|Episode or anime| Episode([Episode])
    Group -->|Show batch| Series{At least half of<br/>series missing?}
    Series -->|Yes| Show([Series])
    Series -->|No| Season
    Group -->|Season packs or smart| Season{At least half of<br/>season missing?}
    Season -->|Yes| Pack([Season])
    Season -->|No| Episode

    click Retry href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/retry-eligibility.md" "Retry eligibility" _blank
```

The default delay is nine hours. Skip it on a forced run or when the date is missing or invalid. Force cannot override Radarr’s availability check on a dated movie. Apply [retry rules](retry-eligibility.md) before filling the run limit.

Count only aired, monitored episodes with known air dates. Exclude season zero from the series count. Incomplete targeting data falls back to one episode. Checked Sonarr searches always use episodes. Allow at most one anime episode per missing run.

[All diagrams](README.md) · [Scheduling contract](../contracts/scheduling.md#missing-titles)
