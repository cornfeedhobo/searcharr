# Ordinary search

With release checks off, Sonarr or Radarr chooses the release. Searcharr sends one command for the selected scope.

```mermaid
flowchart TD
    Post([Submit one command]) --> Result{Submission result?}
    Result -->|Proven non-send or refusal| Fail[Failed]
    Fail --> Free([Return slot<br/>No block or poll])
    Result -->|Lost reply or 5xx| Unknown[Unknown]
    Unknown --> Hold([Charge slot and block target<br/>No trigger count or poll ↗])
    Result -->|2xx| Body{Complete, valid<br/>JSON object?}
    Body -->|No| Unknown
    Body -->|Yes| Count[Count triggered<br/>Keep rate charge]
    Count --> ID{Command ID?}
    ID -->|No| Expired([Expired<br/>No block or poll])
    ID -->|Yes| Submitted[Save submitted item and block ↗]
    Submitted --> Verify([Verify by command ID ↗])

    click Hold href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/retry-eligibility.md" "Retry eligibility" _blank
    click Submitted href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/retry-eligibility.md" "Retry eligibility" _blank
    click Verify href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/command-verification.md" "Command verification" _blank
```

A timeout after possible delivery, empty body (including 204) or malformed reply counts as unknown. A valid `{}` counts as triggered and expires without a block. Apply the [normal retry block](retry-eligibility.md). A forced run still needs a rate slot. If persistence fails, stop and repair the local records without resending the command.

Continue to [command verification](command-verification.md) only with an ID.

[All diagrams](README.md) · [Scheduling contract](../contracts/scheduling.md#history-verification-and-recovery)
