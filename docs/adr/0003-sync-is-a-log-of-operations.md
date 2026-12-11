# 0003. Sync is a log of operations, pulled by a sequence cursor

- Status: accepted
- Date: 2026-12-11

## Context

Devices are offline for hours. When they come back they have to hand over what
they did and find out what they missed, on a connection that may drop half way
through.

Sending the whole document is the tempting shortcut: the device has the latest
state it knows, so it can post that. It fails in three ways. A document upload
is a blind overwrite, so it cannot say what changed and cannot be merged. A
retry after a dropped response is indistinguishable from a second edit. And two
devices posting whole documents lose one of them entirely.

## Decision

Devices send **operations**, never documents:

```
inspection.started | value.set | photo.attached | inspection.submitted | inspection.reviewed
```

Each operation carries:
- `op_id`, generated on the device. It is the idempotency key: a unique index
  on `(inspection_id, op_id)` means a retried push cannot apply twice.
- `client_seq`, the device's own ordering, so the batch is folded in the order
  the technician worked.
- `base_field_rev` for value writes, which is what makes ADR 0002 possible.

The server applies a batch inside one transaction per inspection, guarded by
the revision it read. If another writer got there first the transaction is
retried against the fresh document, which is safe precisely because the
operations are idempotent.

Pull returns documents written after the device's cursor, plus the cursor to
send next time. The cursor is a database-wide sequence, and it is allocated
inside the write transaction.

That detail is the difference between a cursor that works and one that silently
skips records. Allocated outside the transaction, a document can commit with a
lower sequence than one a device has already pulled past, and that device never
sees it. Allocated inside, allocation order and commit order are the same, at
the cost of serialising writers on one counter document. Eight concurrent
pushes take about 200ms in the integration test, which is the evidence that the
serialisation is not the bottleneck here; change streams would remove it
entirely if it ever were.

## Consequences

- A push is repeatable: the device clears an operation only when it has a
  result for it, and a result always comes.
- A batch is answered per operation, so one closed inspection does not cost the
  device the rest of its work.
- The `operations` collection grows without bound. It is the audit trail, so
  that is the intent; a retention policy would be a separate decision.
- Transactions are required, so MongoDB runs as a replica set in development
  too. A standalone server would make the inspection write and its log rows
  non-atomic, and a crash between them would leave a device unable to clear its
  outbox.
- Pull is a poll. A push notification or a change stream would make it
  real-time; the client already syncs on demand and when the app returns to the
  foreground, which is enough for a technician who syncs when they reach
  signal.

## Alternatives considered

- **Whole-document upload with a revision check.** Simple, and it cannot merge
  two devices' work or explain a conflict.
- **Change streams with resume tokens for pull.** MongoDB-native and avoids the
  counter document, at the cost of holding a cursor open per request and an
  opaque token the device has to store.
- **A timestamp cursor.** Two writes in the same millisecond can hide behind
  each other, and clock skew between API instances makes it worse.
