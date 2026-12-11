import AsyncStorage from '@react-native-async-storage/async-storage';
import {
  clientId,
  drafts,
  enqueue,
  nextClientSeq,
  pendingOperations,
  pullCursor,
  removeFromQueue,
  saveDraft,
  setPullCursor,
} from './queue';
import type { Inspection, Operation } from '../api/types';

jest.mock('@react-native-async-storage/async-storage', () => ({
  __esModule: true,
  default: require('../test/asyncStorageMock').default,
}));

function operation(id: string, seq: number): Operation {
  return {
    op_id: id,
    inspection_id: 'insp-1',
    kind: 'value.set',
    client_id: 'device-1',
    client_seq: seq,
    field_key: 'notes',
    value: { text: 'ok' },
    occurred_at: '2026-12-11T08:00:00Z',
  };
}

function draft(id: string): Inspection {
  return {
    id,
    site_id: 'site-1',
    template: { key: 'fire-extinguisher', version: 1 },
    technician_id: 'user-1',
    status: 'draft',
    values: {},
    field_rev: {},
    rev: 1,
    started_at: '2026-12-11T08:00:00Z',
    updated_at: '2026-12-11T08:00:00Z',
  };
}

beforeEach(async () => {
  await AsyncStorage.clear();
});

describe('the offline outbox', () => {
  it('keeps operations in the order they were recorded', async () => {
    await enqueue(operation('op-1', 1));
    await enqueue(operation('op-2', 2));

    const queued = await pendingOperations();
    expect(queued.map((op) => op.op_id)).toEqual(['op-1', 'op-2']);
  });

  it('removes only the operations the server answered', async () => {
    await enqueue(operation('op-1', 1));
    await enqueue(operation('op-2', 2));
    await enqueue(operation('op-3', 3));

    await removeFromQueue(['op-1', 'op-3']);

    const queued = await pendingOperations();
    expect(queued.map((op) => op.op_id)).toEqual(['op-2']);
  });

  it('survives a reload: the queue is on disk, not in memory', async () => {
    await enqueue(operation('op-1', 1));
    const raw = await AsyncStorage.getItem('attest.queue.v1');
    expect(raw).toContain('op-1');
  });

  it('keeps the pull cursor as a number', async () => {
    expect(await pullCursor()).toBe(0);
    await setPullCursor(42);
    expect(await pullCursor()).toBe(42);
  });

  it('stores a draft against its inspection id', async () => {
    await saveDraft(draft('insp-1'));
    const all = await drafts();
    expect(Object.keys(all)).toEqual(['insp-1']);
    expect(all['insp-1']?.status).toBe('draft');
  });

  it('issues an increasing client sequence that survives an empty queue', async () => {
    expect(await nextClientSeq()).toBe(1);
    await enqueue(operation('op-1', 1));
    await removeFromQueue(['op-1']);
    expect(await nextClientSeq()).toBe(2);
  });

  it('gives the device one stable id', async () => {
    const first = await clientId();
    const second = await clientId();
    expect(first).toBe(second);
    expect(first).toMatch(/^device-/);
  });
});
