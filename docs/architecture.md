# Architecture

Attest is one Go module that builds two binaries, a MongoDB database, and a
React Native client. The API is stateless; the worker is the only component
that acts on a schedule.

```mermaid
flowchart LR
    subgraph device
        RN[React Native app<br/>offline queue]
    end

    subgraph server
        API[attestd<br/>HTTP API]
        W[attest-worker<br/>daily snapshots]
    end

    subgraph data
        MG[(MongoDB 8<br/>replica set)]
        BLOB[(blob directory<br/>content-addressed)]
    end

    RN -- "HTTPS, bearer token<br/>operations, not documents" --> API
    RN -- "photo bytes" --> API
    API -- "pgx-free, driver v2<br/>transactions" --> MG
    API -- "SHA-256 keyed files" --> BLOB
    W -- "aggregation pipeline" --> MG
```

## Layers

| Layer | Package | Knows about | Does not know about |
| --- | --- | --- | --- |
| Domain | `internal/domain` | its own rules, `time`, `uuid` | BSON, HTTP, the driver |
| Application | `internal/app` | domain, the store interfaces it declares, token issuance | the driver, `net/http` |
| Infrastructure | `internal/infra/mongo` | the driver, transactions, aggregation | HTTP handlers |
| Transport | `internal/transport/http` | `net/http`, the application services | the driver |
| Worker | `internal/worker` | the application's snapshot service | HTTP |
| Blob | `internal/blob` | the filesystem | everything else |

The dependency arrows point inwards. `internal/app` declares `Store`,
`AuthStore`, `SnapshotStore` and `Reporter`; MongoDB implements them. The
transport layer sees domain types, never BSON.

## The sync path

```mermaid
sequenceDiagram
    participant D as Device (offline queue)
    participant M as Middleware
    participant H as /v1/sync/push
    participant S as SyncService
    participant DB as MongoDB

    D->>M: POST ops[] (op_id, client_seq, base_field_rev)
    M->>M: bearer token, request id
    M->>H: authenticated
    H->>S: Push(client_id, ops)
    S->>DB: BEGIN
    S->>DB: NextSeq (inside the transaction)
    S->>DB: read inspection, read recorded op ids
    Note over S: skip operations already recorded
    S->>DB: fold each operation into the document
    Note over S: stale base_field_rev<br/>becomes a Conflict, value kept
    S->>DB: ReplaceOne where rev = rev read
    S->>DB: append operation results
    S->>DB: COMMIT
    S-->>D: one result per operation
```

If the revision guard fails, the batch is re-applied against the fresh
document. That is safe because operations are idempotent by `op_id`, and it is
why the guard is a filter on `ReplaceOne` rather than a lock.

Pull is the other half:

```mermaid
sequenceDiagram
    participant D as Device
    participant H as /v1/sync/pull
    participant DB as MongoDB

    D->>H: GET since=<cursor>
    H->>DB: find sync_seq > cursor, sort asc, limit
    DB-->>H: documents
    H-->>D: documents + new cursor
```

The cursor is a database-wide counter, not a timestamp: two writes in the same
millisecond must not hide behind each other. See ADR 0003.

## Concurrency

Three mechanisms, each doing one job:

1. **The revision guard** (`ReplaceOne` filtered on `rev`) makes two pushes for
   one inspection linearisable. One wins; the other re-applies on top.
2. **The operation log's unique index** on `(inspection_id, op_id)` makes a
   retried push idempotent, which is what makes the retry above safe.
3. **The sequence counter** is incremented inside the write transaction, which
   costs a serialisation point on one document and buys a cursor whose
   allocation order matches its commit order. Allocating it outside is faster
   and loses records from a pull.

## Failure behaviour

| Failure | Behaviour |
| --- | --- |
| Device loses signal mid-push | The transaction rolls back. The device retries the same operations; the ones that landed are recognised by `op_id`. |
| Two devices write the same field | The later arrival wins, the earlier value is kept in a conflict record and in the operation log. |
| API instance dies mid-request | The transaction rolls back. No partial inspection, no orphan log row. |
| Photo upload fails | No photo id is issued, so the record cannot reference bytes the server does not have. |
| Worker dies mid-run | The snapshot is written under its date; the next run for the same day is a no-op. |
| Database unreachable | `/readyz` fails, requests return 500, the process does not restart itself. |
| Clock skew between API instances | Only affects `captured_at` and `occurred_at`, which are evidence, not ordering. Ordering is the server's sequence. |

## Configuration

Everything comes from the environment, read once at start-up. `ATTEST_MONGO_URI`
and `ATTEST_TOKEN_SECRET` have no safe default and the process refuses to start
without them; everything else has a documented default in `.env.example`.

`ATTEST_ALLOWED_ORIGINS` is empty by default, which disables CORS: a native
deployment does not need it, and the web build of the client has to be named
explicitly.
