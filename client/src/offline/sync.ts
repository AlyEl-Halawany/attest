import { api } from '../api/client';
import type { Inspection, Operation } from '../api/types';
import {
  clientId,
  dropDraft,
  pendingOperations,
  pullCursor,
  removeFromQueue,
  setPullCursor,
} from './queue';

export type SyncOutcome = {
  pushed: number;
  refused: { op_id: string; error: string }[];
  conflicts: number;
  pulled: Inspection[];
  cursor: number;
};

// pushPending sends the queue in batches and clears only what the server
// answered. An operation the server refused stays out of the queue too: it will
// never succeed, so keeping it would block the device forever.
export async function pushPending(batchSize = 50): Promise<SyncOutcome> {
  const queue = await pendingOperations();
  const outcome: SyncOutcome = { pushed: 0, refused: [], conflicts: 0, pulled: [], cursor: 0 };
  if (queue.length === 0) return outcome;

  const device = await clientId();
  for (let i = 0; i < queue.length; i += batchSize) {
    const batch = queue.slice(i, i + batchSize);
    const operations: Operation[] = batch.map(({ queued_at: _queuedAt, ...op }) => op);
    const result = await api.push({ client_id: device, ops: operations });

    const settled: string[] = [];
    for (const applied of result.results) {
      settled.push(applied.op_id);
      if (applied.error) {
        outcome.refused.push({ op_id: applied.op_id, error: applied.error });
      } else if (applied.applied) {
        outcome.pushed += 1;
      }
      if (applied.conflict) outcome.conflicts += 1;
    }
    await removeFromQueue(settled);
  }
  return outcome;
}

// pullChanges asks for everything newer than the stored cursor and replaces the
// local copies. A pulled inspection that is no longer a draft is dropped from
// the draft cache: the server is the record now.
export async function pullChanges(): Promise<SyncOutcome> {
  const since = await pullCursor();
  const result = await api.pull(since);
  await setPullCursor(result.cursor);
  for (const inspection of result.inspections) {
    if (inspection.status !== 'draft') {
      await dropDraft(inspection.id);
    }
  }
  return { pushed: 0, refused: [], conflicts: 0, pulled: result.inspections, cursor: result.cursor };
}

export async function syncNow(): Promise<SyncOutcome> {
  const pushed = await pushPending();
  const pulled = await pullChanges();
  return {
    pushed: pushed.pushed,
    refused: pushed.refused,
    conflicts: pushed.conflicts,
    pulled: pulled.pulled,
    cursor: pulled.cursor,
  };
}
