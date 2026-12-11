# 0004. Photos are content-addressed and uploaded separately

- Status: accepted
- Date: 2026-12-11

## Context

An inspection carries photos: the gauge, the seal, the label. They are megabytes
where the rest of the record is kilobytes, and they are captured in the same
dead zone as everything else.

Putting bytes in the sync batch makes the batch big, and a batch that fails
half way through has to be re-sent in full. Putting bytes in the inspection
document hits MongoDB's 16 MB limit and makes every read of the record carry
them.

## Decision

Photos are uploaded on their own endpoint, before the operation that references
them:

1. The device uploads the bytes to `POST /v1/inspections/{id}/photos`.
2. The server hashes them with SHA-256, writes the blob to a store keyed by
   that hash, and records a `photos` document.
3. The device then pushes a `photo.attached` operation carrying the photo id.

The hash is the identity. The same photo from two devices is one blob and one
row, and a retried upload is a no-op that answers with the existing metadata.

## Consequences

- The sync batch carries ids, not megabytes, which is the difference between a
  sync that finishes on a weak signal and one that does not.
- A photo that never uploaded never gets an id, so a record cannot reference
  bytes the server does not have. The client says so instead of inventing one.
- The blob store is a directory on disk behind a small interface
  (`internal/blob`). That is the right size for a single deployment and the
  wrong size for a fleet: object storage is the next step, and the interface
  exists so that step is a package change.
- Content addressing means deleting a photo cannot be a simple delete: another
  inspection may share the same bytes. Reference counting or a retention job is
  the honest answer, and neither is implemented.
- Photos are served back through an authenticated endpoint, so a URL cannot be
  guessed or shared accidentally.

## Alternatives considered

- **Bytes inside the inspection document.** Hits the document limit and makes
  every read expensive.
- **Bytes inside the sync batch.** Makes the batch large and the retry
  expensive, and couples an image failure to a form failure.
- **Pre-signed uploads straight to object storage.** The right shape at scale,
  and it needs credentials and a bucket that this deployment does not have.
