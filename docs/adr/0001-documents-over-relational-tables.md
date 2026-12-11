# 0001. Store inspections as documents, not relational rows

- Status: accepted
- Date: 2026-12-11

## Context

An inspection is a form filled in on site. The form is not the same everywhere:
a hospital's extinguisher check, a warehouse's alarm panel check and a plant
room's emergency lighting check ask different questions, and a customer that
changes its form part way through the year has two versions in use at once.

The obvious relational shape is a table of inspections plus a table of answers
keyed by field. That works, and it is what most systems do. Its costs are:

- The answer table grows one row per question per inspection, and every read
  of a record joins and reassembles it.
- Reporting over answers means aggregating over a tall table and pivoting in
  the query or in the application.
- The form definition has to live somewhere anyway: a template table with
  fields, and then a mapping from template field to answer row.
- Two devices editing the same record offline need a merge unit. In a row per
  answer the unit is a row, which is workable, but the record the technician
  sees is an assembly, so a conflict is hard to show them in context.

## Decision

Store one document per inspection, holding its answers inline, and store the
form definitions as versioned template documents. An inspection pins
`{key, version}` of the template it was filled against.

MongoDB, with:
- `inspections` — the record, including a `values` map keyed by field key, a
  `field_rev` map, and the conflicts that were resolved on it.
- `templates` — immutable published versions, unique on `(key, version)`.
- `operations` — the append-only log of what each device did, unique on
  `(inspection_id, op_id)`.
- `sites`, `users`, `sessions`, `photos`, `report_snapshots`, `counters`.

## Consequences

- Reading one inspection is one document fetch. There is no assembly step and
  no N+1.
- A form version is immutable, so a record can always be rendered exactly as
  the technician saw it, even after the customer changes the form.
- Reporting runs as aggregation pipelines over documents that already contain
  the answers, so a compliance count is a `$group`, not a join across a tall
  table.
- The schema is enforced in Go, not by the database. A field that is not on the
  pinned template version is refused by the domain layer, and there is no
  column type to catch it. The trade is deliberate: the shape genuinely varies,
  and the alternative is a table of optional columns or a JSON column in a
  relational database, which is the same document model with worse ergonomics.
- Documents have a 16 MB limit. A single inspection is a few kilobytes, and
  photos are stored outside the document for exactly this reason.
- Cross-document consistency needs transactions, which is why MongoDB runs as a
  replica set even in development. See ADR 0003.

## Alternatives considered

- **A row per answer in PostgreSQL.** Correct and familiar. It costs the join
  on every read, the pivot on every report, and a merge unit that is invisible
  to the technician.
- **A JSONB column in PostgreSQL.** Gets the document shape and keeps SQL for
  everything else. Loses the natural per-document concurrency control and makes
  the operations log a second-class citizen.
- **One collection per customer form.** No template table needed, and every
  query becomes customer-specific. Rejected: it moves the variation into the
  database's namespace.
