# Search run

Each instance runs [missing searches](missing-media.md) and [upgrades](upgrades.md) independently. Both share one rolling limit and one delay between search starts.

```mermaid
flowchart TD
    Start([Scheduled or manual run]) --> Ready{Storage available<br/>and job idle?}
    Ready -->|No| Busy([Refuse or skip])
    Ready -->|Yes| Allowed{Schedule permits<br/>or forced?}
    Allowed -->|No| Wait([Wait for next tick])
    Allowed -->|Yes| Mode{Checked mode?}
    Mode -->|Yes| Flags{Indexer flags<br/>match?}
    Flags -->|No| Pause([Pause without progress])
    Mode -->|No| Collect
    Flags -->|Yes| Collect{Which job?}
    Collect -->|Missing| Missing[Collect missing titles ↗]
    Collect -->|Upgrade| Upgrades[Collect upgrades ↗]
    Missing & Upgrades --> Saved{Selected count<br/>committed?}
    Saved -->|No| Stop([Stop run])
    Saved -->|Yes| More{Eligible title left?}
    More -->|No| Finish([Finish run])
    More -->|Yes| Room{Within limits and<br/>safe to continue?}
    Room -->|No| Stop
    Room -->|Yes| Spacing{Instance delay elapsed?}
    Spacing -->|No| Delay[Wait unless cancelled]
    Delay --> Room
    Spacing -->|Yes| Reserve[Reserve slot and<br/>record start together]
    Reserve --> Choice{Search mode?}
    Choice -->|Off| Native[Send command ↗]
    Choice -->|Dry run| Preview[Compare picks ↗]
    Choice -->|Active| Active[Check and grab<br/>if safe ↗]
    Native & Preview & Active --> Next[Record result]
    Next --> More

    click Missing href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/missing-media.md" "Missing media" _blank
    click Upgrades href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/upgrades.md" "Upgrades" _blank
    click Native href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/ordinary-search.md" "Ordinary search" _blank
    click Preview href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/dry-run.md" "Dry run" _blank
    click Active href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/active-search.md" "Active search" _blank
```

Checked modes require readable indexer settings with matching automatic and interactive search flags. A mismatch pauses the run before title selection.

Force bypasses disabled jobs, quiet hours, the missing release delay and ordinary retry blocks. It still respects availability, duplicate protection, checked-search safeguards and limits. The default cap is 25 actions per rolling hour. By default, native commands and interactive searches on the same instance start at least two seconds apart. A grab uses the interactive search’s slot without another wait. Stop on cancellation or storage failure. If all sources fail, finish with an error.

On restart, keep the [selected count](../contracts/scheduling.md#interrupted-selections) even when only some titles have history items.

Follow [ordinary search](ordinary-search.md), [dry run](dry-run.md) or [active search](active-search.md).

[All diagrams](README.md) · [Scheduling contract](../contracts/scheduling.md#scheduling-and-control)
