# 0005. Go for the API, the worker and the reporting

- Status: accepted
- Date: 2026-12-11

## Context

The service is an API over MongoDB, a sync protocol, a background worker and
reporting pipelines. The interesting parts are the transaction boundaries, the
idempotency and the aggregation, not the language.

## Decision

Go, with the standard library's HTTP router, `go.mongodb.org/mongo-driver/v2`,
`log/slog`, and aggregation pipelines written as BSON.

No web framework, no ODM. The layering is the same as the sibling project:
`domain` holds rules, `app` holds use cases behind interfaces, `infra/mongo`
implements them, `transport/http` is the API, `worker` is the loop.

## Consequences

- Two small static binaries from one module: the API and the worker.
- The driver is used directly, so sessions, transactions, write concerns and
  duplicate-key detection are all explicit. The idempotency guarantee depends on
  recognising `E11000` precisely.
- BSON pipelines are less readable than SQL. The compliance report is one
  pipeline in `internal/infra/mongo/reports.go` with a comment per stage, which
  is the mitigation.
- More code than a framework would produce for CRUD, and the team owns request
  decoding, error mapping and middleware. For a service this size that is a few
  hundred lines.
- Go's type system does not model the document as tightly as a language with
  sum types. The template-to-value validation is explicit code with tests.

## Alternatives considered

- **Node and TypeScript**, sharing a language with the client. Gives up static
  binaries and predictable memory, and the sync path is exactly the kind of
  concurrent code where that matters.
- **C# and ASP.NET**, which the author uses on another project. Equally
  suitable; Go was chosen for the deployment story and the worker loop.
- **A Python service with an ODM.** Fastest to write, slowest to reason about
  under a transaction retry.
