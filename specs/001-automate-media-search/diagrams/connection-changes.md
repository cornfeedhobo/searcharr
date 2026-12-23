# Connection changes

Each connection represents one Sonarr or Radarr library. Changing the app type or switching libraries requires a new connection.

```mermaid
flowchart TD
    Save([Save connection]) --> Kind{New connection?}
    Kind -->|Yes| Key{API key supplied?}
    Key -->|No| Invalid([Reject incomplete form])
    Key -->|Yes| Unique
    Kind -->|No| Type{Same app type?}
    Type -->|No| Reject([422 · Type cannot change])
    Type -->|Yes| Move{URL changed?}
    Move -->|No| Keep[Keep stored key if blank]
    Move -->|Yes| Confirm{Fresh key and same<br/>library confirmed?}
    Confirm -->|No| Refuse([400 · Keep old settings])
    Confirm -->|Yes| Unique
    Keep --> Unique{Another connection with<br/>this type and URL?}
    Unique -->|Yes| Conflict([409 · Duplicate])
    Unique -->|No| Commit([Save URL and key together])
```

Compare URLs after trimming whitespace and trailing slashes. Disabled connections count. A confirmed move keeps the instance ID, search progress, pending commands and rate usage. The old key never goes to the new address.

[All diagrams](README.md) · [HTTP contract](../contracts/http.md#instance-configuration)
