# Grab result

After [active search](active-search.md) sends the grab, never retry the request or try another release for this title in the same attempt.

```mermaid
flowchart TD
    Send([POST /release ↗]) --> Answer{Upstream result?}
    Answer -->|Accepted| Grab[grabbed<br/>Record grabbed item]
    Answer -->|Lost reply, 5xx or unreadable| Unknown[grab_uncertain<br/>Record failed item]
    Answer -->|No connection or refusal| Refused[grab_failed<br/>Record failed item]
    Unknown --> Check[Advise queue inspection]
    Grab & Check --> Hold[Set grab time and hold target ↗]
    Refused --> Pause[Apply error pause only ↗]
    Hold & Pause --> Save{Local transaction<br/>committed?}
    Save -->|Yes| Done([Settle without polling])
    Save -->|No| Stop([Stop and reconcile<br/>Prevent repeat submission])

    click Send href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/active-search.md" "Active search" _blank
    click Hold href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/retry-eligibility.md" "Retry eligibility" _blank
    click Pause href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/retry-eligibility.md" "Retry eligibility" _blank
```

A timeout after sending is uncertain. A 3xx or 4xx is a refusal. Confirmed and uncertain grabs share the same [retry protection](retry-eligibility.md). For a Sonarr upgrade, also hold the known season against ordinary season commands. Acceptance alone does not prove a download or import.

[All diagrams](README.md) · [Checked search contract](../contracts/checked-search.md#outcomes-and-persistence)
