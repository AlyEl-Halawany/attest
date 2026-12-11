# Attest

Field inspection for technicians who have no signal where the work happens.

A technician opens the app in a plant room, picks a site, and fills in the form
that site uses. Every answer is written to the device first. Photos and a
location stamp go with it. Hours later, back in signal, the app sends what it
recorded and picks up everything it missed. If two devices edited the same
field while both were offline, the record shows which value won and which one
was overwritten, so a supervisor can see it rather than wonder about it.

The form is not the same everywhere: a hospital's extinguisher check and a
warehouse's alarm panel check ask different questions, and a customer that
changes its form keeps both versions in use. That is why an inspection is a
document rather than a row per answer, and why it pins the form version it was
filled against.

## How sync works

Devices send **operations**, never documents:

```
inspection.started · value.set · photo.attached · inspection.submitted · inspection.reviewed
```

Each operation has an id the device generated, which makes a retried push
harmless, and the field revision the device had, which is how a stale write is
noticed. The server folds a batch inside one transaction per inspection and
answers every operation individually, so one refused operation does not cost
the device the rest of its work.

Pull returns everything written after the device's cursor. The cursor is a
database sequence, not a timestamp, because two writes in the same millisecond
must not be able to hide behind each other.

Conflicts resolve per field: the later arrival wins, and the value it
overwrote is kept in a conflict record on the document and in the operation
log. Nothing is silently dropped, and the app shows both values.

## Layout

```
api/openapi.yaml        the contract; the client's types are generated from it
backend/                one Go module, two binaries
  cmd/attestd           the HTTP API
  cmd/attest-worker     the scheduled jobs
  internal/domain       templates, inspections, operations, the rules
  internal/app          use cases: sync, auth, snapshots, reporting
  internal/infra/mongo  the store, transactions, aggregation pipelines
  internal/transport    the API surface
  internal/worker       the loop
  internal/blob         content-addressed photo storage
client/                 Expo + TypeScript + React Navigation + Redux Toolkit
  src/offline           the outbox, the pull cursor, the sync driver
  src/screens           sign in, inspections, start, form, record, sync
docs/                   architecture, data model, ADRs
```

## Running it

With Docker:

```
docker compose up --build
```

That brings up MongoDB as a single-node replica set, the API on :8080 and the
worker. The API creates its indexes at start-up.

> The compose file has not been run in the environment this project was built
> in, which has no Docker. It is written from the same configuration the
> binaries were tested with, and it is not evidence of anything until someone
> runs it.

Without Docker, with a MongoDB 8 server:

```
mongod --dbpath ./.data/db --replSet rs0 --port 27017 --fork --logpath ./.data/mongod.log
mongosh --eval 'rs.initiate()'          # once, for the transactions the sync path needs
export ATTEST_MONGO_URI='mongodb://localhost:27017/?directConnection=true'
export ATTEST_TOKEN_SECRET='at-least-32-characters-long-secret'
make run-api                            # serves on :8080
make run-worker                         # in a second shell
```

The first account to register becomes a supervisor, so a fresh database is
usable without a seed script. Everyone after that is a technician.

The client:

```
cd client
npm install
export EXPO_PUBLIC_API_URL='http://<your-machine>:8080'
npm start
```

On a device, `localhost` is the device, so the API URL has to be the machine
running the API on the same network. To run the app in a browser, build the web
target and add its origin to `ATTEST_ALLOWED_ORIGINS`:

```
EXPO_PUBLIC_API_URL=http://localhost:8080 npx expo export --platform web --output-dir dist
```

## Tests

```
make test             # unit and integration tests; integration skips without a database
make race             # everything, with the race detector
```

Integration tests create and drop their own database. Point
`ATTEST_TEST_MONGO_URI` at a server where that is allowed, and at a replica set:
`mongodb://127.0.0.1:27018`.

```
cd client
npm run typecheck     # tsc --noEmit
npm test              # jest: the outbox and the sync driver
```

## Screens

The screens below are the app's own components with real state: the client
built for the web (`expo export --platform web`, react-native-web), driving a
running API against a real MongoDB. Nothing is mocked.
`client/scripts/capture-screens.mjs` reproduces them.

They are web rendering, not device captures. Navigation transitions are browser
transitions, there is no system status bar, and type falls back to web fonts
instead of the platform's system font. Camera and GPS are device APIs that the
web build cannot exercise, so no screen here shows a photo being captured or a
location fix being taken; those paths are covered by the API tests, not by these
images.

| | |
| --- | --- |
| ![Sign in](docs/images/01-sign-in.png) | ![Inspections](docs/images/03-inspections.png) |
| Sign in. The queue works without one; the app needs an account to sync. | Inspections on the device and on the server, with the outbox count. |
| ![Start](docs/images/04-start.png) | ![Form](docs/images/05-form.png) |
| Starting an inspection is local: the device mints the id and stamps what it knows. | The form renders from the pinned template version, with required fields flagged until answered. |

## Documentation

- [Architecture](docs/architecture.md): layers, the sync path, concurrency, failure behaviour.
- [Data model](docs/data-model.md): the documents, states, indexes.
- [ADR 0001](docs/adr/0001-documents-over-relational-tables.md): documents over relational tables.
- [ADR 0002](docs/adr/0002-conflicts-are-resolved-and-kept.md): per-field conflict resolution.
- [ADR 0003](docs/adr/0003-sync-is-a-log-of-operations.md): the operation log and the cursor.
- [ADR 0004](docs/adr/0004-photos-are-content-addressed.md): content-addressed photos.
- [ADR 0005](docs/adr/0005-go-and-mongodb.md): Go for the API and the worker.
- [OpenAPI specification](api/openapi.yaml).

## Status

The backend is complete: domain rules, the sync protocol with its conflict
resolution, auth with refresh rotation, photo upload, reporting pipelines, the
daily snapshot worker, unit tests, and integration tests against a real MongoDB
running as a replica set.

The client is implemented and typechecks: the offline outbox, template-driven
forms, photo upload, location stamping, the sync screen and the record view with
its conflicts. It has not been run on a phone or a simulator from this
repository, so the device-specific paths (camera, GPS, push) are unverified
here, and the screenshots above are the web build.

The worker runs one job, the daily compliance snapshot. Retention of the
operation log and deletion of photos are not implemented; both are noted in the
ADRs where they would matter.
