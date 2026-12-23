# Command verification

Poll only submitted [ordinary searches](ordinary-search.md) with an ID. Read the command’s `status` field.

```mermaid
flowchart TD
    Start([Verification pass]) --> Batch[Next 50 submitted IDs at most<br/>per instance ↗]
    Batch --> Poll[Read status and advance cursor]
    Poll --> Reply{Response?}
    Reply -->|404| Expired([Expired<br/>Keep block])
    Reply -->|Read error| Pending[Pending<br/>Keep check time]
    Reply -->|Valid object| State{Status?}
    State -->|Completed| Done([Verified<br/>Keep block])
    State -->|Failure| Failed([Failed<br/>Release own block])
    State -->|Other| Age{24 hours old?}
    Age -->|Yes| Expired
    Age -->|No| Checked[Record check time]
    Pending & Checked --> Later([Revisit on a later traversal])

    click Batch href "https://github.com/cornfeedhobo/searcharr/blob/main/specs/001-automate-media-search/diagrams/ordinary-search.md" "Ordinary search" _blank
```

Visit command IDs in ascending order up to the highest pending ID captured at the start of the traversal. Resume after the last attempted command, even on read errors. Wrap on the next pass after exhausting the set. Restart resets the cursor.

Invalid responses count as read errors. Failed, aborted, cancelled and orphaned commands count as failures. A newer search can own the same block, so release it only when the item ID still matches. Always read the remote status before applying the 24-hour limit.

On restart, [recompute interrupted runs](../contracts/scheduling.md#history-verification-and-recovery) from their items. An empty run becomes an error. Only submitted items require more polling. Settle terminal items immediately, keep existing errors and never resubmit a search.

[All diagrams](README.md) · [Scheduling contract](../contracts/scheduling.md#history-verification-and-recovery)
