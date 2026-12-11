# 0002. Resolve conflicts per field, keep the losing value

- Status: accepted
- Date: 2026-12-11

## Context

Two technicians can work on the same inspection, or one technician can have the
same inspection open on a phone and a tablet. With no signal there is no way to
prevent both from writing. When they sync, something has to decide.

The requirement is that a conflict is resolved rather than lost: a supervisor
has to be able to see that a value was overwritten, what it was, and which
device wrote it.

## Decision

Every inspection carries a revision per field (`field_rev`). When a device
edits a field it sends the revision it had (`base_field_rev`). The server
compares:

- If `base_field_rev` is current, the write applies normally.
- If the server is ahead, the write still applies (arrival order wins) and a
  `Conflict` is recorded on the document with both values, the operation id,
  the device id and the resolution. The losing operation also stays in the
  `operations` log forever, so the record of what happened is not only the
  summary on the document.

Nothing is merged field by field into a third value. A gauge reading is either
green or low; inventing a middle answer would be worse than picking one.

## Consequences

- The rule is deterministic and cheap: the last writer by server arrival wins,
  and every other writer's value survives in two places.
- A technician never loses the form: their write is accepted even when it is
  stale, so their device can clear its outbox.
- The supervisor's review screen has to show conflicts, or the promise is
  invisible. The client shows the kept and the overwritten value side by side.
- Two writes to the same field from the same revision resolve to whichever the
  server saw second, which depends on network timing. That is a real property
  of the design, and the conflict record is what makes it acceptable.
- The document grows with its conflicts. A form with a hundred fields edited
  from three devices in the same window would carry a long conflict list; in
  practice a conflict means two people did the same check twice, which is rare
  and worth seeing.

## Alternatives considered

- **Last-writer-wins per document.** Simplest, and it throws away a whole
  form's answers from one device. Rejected outright.
- **CRDTs per field.** Correct without a server deciding, at the cost of
  tombstones and merge metadata in every value, and a conflict that never
  surfaces to a person. For a compliance record, a visible conflict is better
  than a silent merge.
- **Refuse the stale write and make the device merge.** Keeps the server
  simple, and leaves the technician with an unresolved form and no supervisor
  in sight, which is the situation the app exists to avoid.
