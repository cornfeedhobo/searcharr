# Discard

Discard removes the entire download and its files from the client. The operator chooses whether to blocklist it. The default is on.

```mermaid
flowchart TD
    Ask([Review removal warning]) --> Confirm{Explicit confirmation?}
    Confirm -->|No| Cancel([Cancel without removing files])
    Confirm -->|Yes| Safe{Live queue and<br/>conflict checks pass? ↗}
    Safe -->|No or uncertain| Stop([Send nothing])
    Safe -->|Yes| Token{Single-use token valid?}
    Token -->|No| Stop
    Token -->|Yes| Delete[Consume token and send one<br/>DELETE for the first fresh queue ID]
    Delete --> Result{Result?}
    Result -->|Success| Done([Discarded])
    Result -->|404| Gone([Already handled · 409])
    Result -->|Other refusal| Fail([Refused])
    Result -->|Lost reply, timeout or 5xx| Unsure[Report uncertainty<br/>Inspect the queue]
    Unsure --> Guard[Block import and discard<br/>for 600 seconds]
    Guard --> Expire([Review again with a new token<br/>and repeat all checks])

    click Safe href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/manual-actions.md" "Manual actions" _blank
```

Use the shared [manual action checks](manual-actions.md). A proven failure to send or a 3xx or other 4xx response counts as refusal. Uncertainty after sending blocks both actions for this instance and download. Edits, new commands and queue refreshes cannot lift the guard early. Restart clears it. Expiry never retries the deletion.

[All diagrams](README.md) · [Imports contract](../contracts/imports.md#discard-outcomes)
