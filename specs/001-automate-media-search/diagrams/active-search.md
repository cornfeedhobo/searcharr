# Active search

Searcharr considers one target at a time. A passing release still needs a fresh safety check immediately before submission.

```mermaid
flowchart TD
    Start([Selected title]) --> Initial{Initial checks?}
    Initial -->|Unreadable| Error([Error · Pause title ↗])
    Initial -->|Unmonitored or queued| Change([Changed<br/>Keep progress])
    Initial -->|Ready| Select[Check approved releases ↗]
    Select --> Pick{Selection result?}
    Pick -->|Inconclusive| Error
    Pick -->|Reliable miss| Miss([Record no hit<br/>Apply retry rule ↗])
    Pick -->|First pass| Fresh[Reload queue and target]
    Fresh --> Safe{Fresh checks?}
    Safe -->|Inconclusive| Error
    Safe -->|Changed| Change
    Safe -->|Unchanged| Ready{Still running with<br/>storage available?}
    Ready -->|No| Stop([No grab])
    Ready -->|Yes| Send([Submit one grab ↗])

    click Error href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/retry-eligibility.md" "Retry eligibility" _blank
    click Select href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/release-selection.md" "Release selection" _blank
    click Miss href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/retry-eligibility.md" "Retry eligibility" _blank
    click Send href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/grab-result.md" "Grab result" _blank
```

After [release selection](release-selection.md), recheck the movie or both the episode and its parent series. A new download, file change, lost monitoring or reassigned quality profile yields `changed_meanwhile`. Missing safety fields yield `error`. Neither permits a grab.

Continue to [grab result](grab-result.md) after submission.

[All diagrams](README.md) · [Checked search contract](../contracts/checked-search.md#run-sequence)
