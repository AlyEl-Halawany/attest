import AsyncStorage from '@react-native-async-storage/async-storage';
import type { Inspection, Operation, Template } from '../api/types';

// The offline store. Everything a technician needs to keep working with no
// signal lives here: the operations they have recorded but not yet sent, the
// inspections those operations belong to, and the form versions they are
// filling in.
//
// It is deliberately a plain keyed store rather than a local database. What it
// holds is a queue and a cache, not a second source of truth: the server owns
// the inspection, and the queue is replayed against it.

const QUEUE_KEY = 'attest.queue.v1';
const DRAFTS_KEY = 'attest.drafts.v1';
const TEMPLATES_KEY = 'attest.templates.v1';
const CURSOR_KEY = 'attest.cursor.v1';
const CLIENT_ID_KEY = 'attest.clientId.v1';
const CLIENT_SEQ_KEY = 'attest.clientSeq.v1';

export type QueuedOp = Operation & { queued_at: string };

async function readJson<T>(key: string, fallback: T): Promise<T> {
  const raw = await AsyncStorage.getItem(key);
  if (!raw) return fallback;
  try {
    return JSON.parse(raw) as T;
  } catch {
    return fallback;
  }
}

async function writeJson(key: string, value: unknown): Promise<void> {
  await AsyncStorage.setItem(key, JSON.stringify(value));
}

// The device id is stable across restarts: it is how the server tells two
// devices apart in a conflict record.
export async function clientId(): Promise<string> {
  const existing = await AsyncStorage.getItem(CLIENT_ID_KEY);
  if (existing) return existing;
  const created = `device-${Math.random().toString(36).slice(2, 10)}${Date.now().toString(36)}`;
  await AsyncStorage.setItem(CLIENT_ID_KEY, created);
  return created;
}

export async function pendingOperations(): Promise<QueuedOp[]> {
  return readJson<QueuedOp[]>(QUEUE_KEY, []);
}

export async function enqueue(operation: Operation): Promise<void> {
  const queue = await pendingOperations();
  // An operation id is generated once, on the device, and never reused: that
  // is what makes a retried push safe.
  queue.push({ ...operation, queued_at: new Date().toISOString() });
  await writeJson(QUEUE_KEY, queue);
}

export async function removeFromQueue(opIds: string[]): Promise<void> {
  const queue = await pendingOperations();
  const remaining = queue.filter((op) => !opIds.includes(op.op_id));
  await writeJson(QUEUE_KEY, remaining);
}

export async function drafts(): Promise<Record<string, Inspection>> {
  return readJson<Record<string, Inspection>>(DRAFTS_KEY, {});
}

export async function saveDraft(inspection: Inspection): Promise<void> {
  const all = await drafts();
  all[inspection.id] = inspection;
  await writeJson(DRAFTS_KEY, all);
}

export async function dropDraft(id: string): Promise<void> {
  const all = await drafts();
  delete all[id];
  await writeJson(DRAFTS_KEY, all);
}

export async function cachedTemplates(): Promise<Record<string, Template>> {
  return readJson<Record<string, Template>>(TEMPLATES_KEY, {});
}

export async function cacheTemplate(template: Template): Promise<void> {
  const all = await cachedTemplates();
  all[`${template.key}@${template.version}`] = template;
  await writeJson(TEMPLATES_KEY, all);
}

export async function cachedTemplate(key: string, version: number): Promise<Template | null> {
  const all = await cachedTemplates();
  return all[`${key}@${version}`] ?? null;
}

export async function pullCursor(): Promise<number> {
  const raw = await AsyncStorage.getItem(CURSOR_KEY);
  const parsed = Number(raw);
  return Number.isFinite(parsed) ? parsed : 0;
}

export async function setPullCursor(cursor: number): Promise<void> {
  await AsyncStorage.setItem(CURSOR_KEY, String(cursor));
}

export async function clearOfflineState(): Promise<void> {
  for (const key of [QUEUE_KEY, DRAFTS_KEY, TEMPLATES_KEY, CURSOR_KEY, CLIENT_SEQ_KEY]) {
    await AsyncStorage.removeItem(key);
  }
}

// nextClientSeq keeps the device's operations ordered within a batch. It is
// persisted rather than derived from the queue: deriving it would restart at 1
// every time the queue drained, and the server folds a batch in this order.
export async function nextClientSeq(): Promise<number> {
  const raw = await AsyncStorage.getItem(CLIENT_SEQ_KEY);
  const current = Number(raw ?? '0');
  const next = (Number.isFinite(current) ? current : 0) + 1;
  await AsyncStorage.setItem(CLIENT_SEQ_KEY, String(next));
  return next;
}

export function newOpId(): string {
  return `op-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}
