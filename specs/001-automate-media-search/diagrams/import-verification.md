# Import verification

Poll only [import commands](import.md) that Searcharr submitted to this instance. A completed command still needs evidence that the files were imported.

```mermaid
flowchart TD
    Poll([Poll tracked command ↗]) --> State{Remote status?}
    State -->|Running| Running[Running]
    Running --> Wait[Wait 3 seconds<br/>Up to 120 s]
    Wait --> Poll
    State -->|Failure| Fail([Failed])
    State -->|Other| Unknown([Unknown])
    State -->|Completed| Evidence[Check queue, then<br/>history if clear]
    Evidence --> Valid{Reliable reads<br/>and stable app?}
    Valid -->|No| Unknown
    Valid -->|Yes| Queue{Any queue row left?}
    Queue -->|Yes| Age{Under 100 s<br/>since sent?}
    Age -->|Yes| Confirm[Confirming]
    Confirm --> Wait
    Age -->|No| Partial([Unconfirmed<br/>Check files])
    Queue -->|No| Event{Import event for this download<br/>at or after queue time?}
    Event -->|No| Unknown
    Event -->|Yes| Success([Imported])

    click Poll href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/import.md" "Import" _blank
```

Queued or started commands are running. Failed, aborted or cancelled commands are failures. An orphaned command, remote 404 or unexpected status gives an unknown result.

The app must report the same start time before and after the evidence reads, earlier than the command’s queue time. Check [each import event](../contracts/imports.md#history-matching) for the exact download ID and compare its timestamp with the command’s `queued` time as UTC instants. Ignore older, unrelated or malformed events. A grab event alone is insufficient. Retry transient poll errors only within the budget. At 120 seconds stop polling and report still running or unconfirmed.

[All diagrams](README.md) · [Imports contract](../contracts/imports.md#import-outcomes)
