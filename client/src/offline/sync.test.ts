import AsyncStorage from '@react-native-async-storage/async-storage';
import { enqueue, pendingOperations, pullCursor } from './queue';
import { pullChanges, pushPending } from './sync';
import { api } from '../api/client';
import type { Operation, PushResult } from '../api/types';

jest.mock('@react-native-async-storage/async-storage', () => ({
  __esModule: true,
  default: require('../test/asyncStorageMock').default,
}));

jest.mock('../api/client', () => ({
  api: {
    push: jest.fn(),
    pull: jest.fn(),
  },
}));

const pushMock = api.push as jest.Mock;
const pullMock = api.pull as jest.Mock;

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

function pushResult(entries: PushResult['results']): PushResult {
  return { results: entries, server_seq: 10 };
}

beforeEach(async () => {
  await AsyncStorage.clear();
  jest.clearAllMocks();
});

describe('pushing the outbox', () => {
  it('clears an operation only when the server answered it', async () => {
    await enqueue(operation('op-1', 1));
    await enqueue(operation('op-2', 2));

    // The server answered one of the two, which is what a dropped response
    // looks like from the device's side.
    pushMock.mockResolvedValue(pushResult([{ op_id: 'op-1', inspection_id: 'insp-1', kind: 'value.set', applied: true, rev: 2 }]));

    const outcome = await pushPending();

    expect(outcome.pushed).toBe(1);
    const queued = await pendingOperations();
    expect(queued.map((op) => op.op_id)).toEqual(['op-2']);
  });

  it('drops an operation the server refused, because it will never succeed', async () => {
    await enqueue(operation('op-1', 1));
    pushMock.mockResolvedValue(
      pushResult([
        { op_id: 'op-1', inspection_id: 'insp-1', kind: 'value.set', applied: false, rev: 3, error: 'inspection closed' },
      ]),
    );

    const outcome = await pushPending();

    expect(outcome.refused).toEqual([{ op_id: 'op-1', error: 'inspection closed' }]);
    expect(await pendingOperations()).toEqual([]);
  });

  it('counts the conflicts the server reported', async () => {
    await enqueue(operation('op-1', 1));
    pushMock.mockResolvedValue(
      pushResult([
        {
          op_id: 'op-1',
          inspection_id: 'insp-1',
          kind: 'value.set',
          applied: true,
          rev: 4,
          conflict: {
            field_key: 'notes',
            losing_value: { text: 'older' },
            winning_value: { text: 'ok' },
            resolution: 'last writer wins',
          },
        },
      ]),
    );

    const outcome = await pushPending();
    expect(outcome.conflicts).toBe(1);
  });

  it('sends nothing when the outbox is empty', async () => {
    const outcome = await pushPending();
    expect(pushMock).not.toHaveBeenCalled();
    expect(outcome.pushed).toBe(0);
  });
});

describe('pulling changes', () => {
  it('stores the cursor the server returned', async () => {
    pullMock.mockResolvedValue({ inspections: [], cursor: 77 });
    await pullChanges();
    expect(await pullCursor()).toBe(77);
  });

  it('asks for everything after the stored cursor', async () => {
    pullMock.mockResolvedValue({ inspections: [], cursor: 12 });
    await pullChanges();
    pullMock.mockResolvedValue({ inspections: [], cursor: 20 });
    await pullChanges();

    expect(pullMock.mock.calls[0]?.[0]).toBe(0);
    expect(pullMock.mock.calls[1]?.[0]).toBe(12);
  });
});
