# Data model

Nine collections. The document at the centre is the inspection; the rest
describe it, version its form, or record how it got here:

`users`, `sessions`, `templates`, `sites`, `inspections`, `operations`,
`photos`, `report_snapshots`, `counters`.

`counters` is a single document holding the sync sequence; it is not drawn
below because nothing in the domain points at it.

```mermaid
erDiagram
    sites ||--o{ inspections : "is inspected by"
    templates ||--o{ inspections : "pins a version"
    inspections ||--o{ operations : "is built from"
    inspections ||--o{ photos : "carries"
    users ||--o{ inspections : "captures"
    users ||--o{ sessions : "signs in with"
    inspections }o--o{ report_snapshots : "is counted into"

    inspections {
        string _id PK
        string site_id FK
        object template "key, version"
        string technician_id FK
        string status "draft|submitted|reviewed"
        object values "field key to answer"
        object field_rev "field key to revision"
        array conflicts
        int64 rev
        int64 sync_seq
        date started_at
        date submitted_at
        object location "lat, lon, accuracy"
    }
    operations {
        string op_id "idempotency key"
        string inspection_id FK
        string kind
        string client_id
        int64 client_seq
        bool applied
        object conflict
    }
    templates {
        string key
        int version
        string title
        array fields
    }
    photos {
        string _id PK
        string inspection_id FK
        string sha256 UK
        int64 size
    }
    sites {
        string _id PK
        string name
        string customer
        string template_key
    }
```

## The inspection document

An inspection is one document, because that is what the technician fills in:

- `values` maps a field key to an answer. The answer's shape follows the
  field's type: `text`, `number`, `bool`, `choice`, `photos`, `signature` or
  `geo`. Only the member matching the type is set.
- `field_rev` maps a field key to a revision. It is what lets a device say "I
  edited this when it was at revision 3" and have the server notice that
  somebody else got there first.
- `conflicts` holds the fields where that happened: the kept value, the
  overwritten value, both operation ids, the device, and the resolution.
- `rev` is the document revision, `sync_seq` is the database-wide sequence the
  pull cursor reads.
- `template` pins `{key, version}`. Published template versions are immutable,
  so a record always renders as the technician saw it.

## Status

```mermaid
stateDiagram-v2
    [*] --> draft: started on the device
    draft --> submitted: every required field answered
    submitted --> reviewed: a supervisor records a verdict
    draft --> draft: edits, from any device
```

Only `draft` accepts edits. A submission is the technician attesting the record
is complete, and after that it is evidence: the API refuses value writes to it
with `409 inspection_closed`.

A review carries a severity (`pass`, `minor`, `major`, `critical`) rather than a
separate rejected state. A record that has to be redone is a new inspection; the
reviewed one stays as it was captured, with the verdict on it. There is no
rejection transition because nothing in the product needed one, and an unused
state is a claim the code cannot keep.

## Operations

`operations` is the append-only log of what devices did. One row per operation,
unique on `(inspection_id, op_id)`.

It exists for three reasons: it is the idempotency record, it is the audit
trail, and it is where a losing value survives a conflict. Rows are never
updated or deleted.

## Indexes

| Index | Collection | Serves |
| --- | --- | --- |
| `inspections_sync_seq` | inspections | the pull query: `sync_seq > cursor` |
| `inspections_site` | inspections | a site's inspections, newest first |
| `inspections_technician` | inspections | a technician's own work |
| `inspections_status` | inspections | the supervisor's review queue |
| `operations_idempotency` (unique) | operations | a retried push |
| `templates_key_version_unique` | templates | immutable published versions |
| `photos_sha_unique` (unique) | photos | one blob per distinct photo |
| `sessions_token_unique` | sessions | refresh token lookup |
| `users_email_unique` | users | one account per address |

## Snapshots

`report_snapshots` holds one document per day, `_id` being the date, so a second
run for the same day is a no-op rather than a duplicate. Each snapshot holds the
compliance rows the aggregation produced, which is what makes a year of history
readable without re-running the pipeline over every inspection.
