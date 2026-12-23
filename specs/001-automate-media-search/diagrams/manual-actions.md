# Manual actions

Group blocked queue rows by instance and download ID. Only a signed-in operator can authorize an import or discard.

```mermaid
flowchart TD
    Review([Review download and receive token]) --> Confirm{Explicit confirmation?}
    Confirm -->|No| Cancel([Leave download alone])
    Confirm -->|Yes| Ready{Instance enabled,<br/>download idle and<br/>storage ready?}
    Ready -->|No| Block([Refuse action])
    Ready -->|Yes| Guard{Discard guard active?}
    Guard -->|Yes| Block
    Guard -->|No| Live{Still blocked in<br/>the live queue?}
    Live -->|No or unreadable| Stop([Send nothing])
    Live -->|Yes| Action{Action?}
    Action -->|Import| Proposal{Import proposal<br/>fresh and safe? ↗}
    Proposal -->|No| Stop
    Action -->|Discard| Discard[Discard<br/>No proposal needed ↗]
    Proposal -->|Yes| Safe
    Discard --> Safe{Final checks<br/>pass?}
    Safe -->|No or uncertain| Stop
    Safe -->|Yes| Token{Consume valid token<br/>under exclusive access?}
    Token -->|No| Replay([409 · Review again])
    Token -->|Yes| Send([Send the confirmed action once])

    click Proposal href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/import.md" "Import" _blank
    click Discard href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/discard.md" "Discard" _blank
```

Verify that no uncertainty guard applies and check running manual imports by download ID and, for imports, proposed paths. A conflicting command prevents submission. Recheck the instance revision immediately before writing.

[Import](import.md) requires a safe proposal. [Discard](discard.md) can proceed without one. Each token expires after ten minutes. Replaying it after success sends no second mutation, even if the queue still looks unchanged. Restart clears tokens and both in-memory guards.

[All diagrams](README.md) · [Imports contract](../contracts/imports.md#actions-and-race-handling)
