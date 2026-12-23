# Import

Build the request from a fresh proposal after operator confirmation. The [manual action checks](manual-actions.md) apply to every submission.

```mermaid
flowchart TD
    Review([Reload reviewed proposal]) --> Key{Same proposal key?}
    Key -->|No| Stale([Reject stale proposal])
    Key -->|Yes| Video{Qualifying videos<br/>without objections?}
    Video -->|No| Lock([Lock import])
    Video -->|Yes| Valid{Valid targets, quality<br/>and full paths?}
    Valid -->|No| Lock
    Valid -->|Yes| Unique{Distinct movie or<br/>episode targets?}
    Unique -->|No| Lock
    Unique -->|Yes| Ready{Final conflict and<br/>revision checks pass? ↗}
    Ready -->|No| Stop([Send nothing])
    Ready -->|Yes| Token{Single-use token valid?}
    Token -->|No| Stop
    Token -->|Yes| Submit[Consume token and<br/>send one ManualImport]
    Submit --> Reply{Result?}
    Reply -->|Refused| Fail([Report refusal])
    Reply -->|Uncertain| Guard([Block both actions<br/>Inspect queue])
    Reply -->|Valid command ID| Track([Track import command ↗])

    click Ready href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/manual-actions.md" "Manual actions" _blank
    click Track href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/import-verification.md" "Import verification" _blank
```

A video must meet the 50 MiB minimum and extension rules and exclude samples. One video may cover several episodes. Two videos cannot claim the same episode. Advisory mismatches and coverage warnings remain visible at confirmation.

A lost response, missing command ID, 5xx or connection edit during submission is uncertain. Guard both actions for 600 seconds or until a new matching import ID appears, then recheck running commands. Never resubmit automatically. Continue to [import verification](import-verification.md) for a tracked ID.

[All diagrams](README.md) · [Imports contract](../contracts/imports.md#proposal-and-import-lock)
