import * as SecureStore from 'expo-secure-store';
import { Platform } from 'react-native';
import type { Session } from './types';

const KEY = 'attest.session';

// SecureStore is native-only. The web build, which is how the screenshots are
// taken, falls back to localStorage.
const storage = {
  async get(key: string): Promise<string | null> {
    if (Platform.OS === 'web') return globalThis.localStorage?.getItem(key) ?? null;
    return SecureStore.getItemAsync(key);
  },
  async set(key: string, value: string): Promise<void> {
    if (Platform.OS === 'web') {
      globalThis.localStorage?.setItem(key, value);
      return;
    }
    await SecureStore.setItemAsync(key, value);
  },
  async remove(key: string): Promise<void> {
    if (Platform.OS === 'web') {
      globalThis.localStorage?.removeItem(key);
      return;
    }
    await SecureStore.deleteItemAsync(key);
  },
};

let cached: Session | null = null;

export async function loadSession(): Promise<Session | null> {
  if (cached) return cached;
  const raw = await storage.get(KEY);
  if (!raw) return null;
  try {
    cached = JSON.parse(raw) as Session;
    return cached;
  } catch {
    await storage.remove(KEY);
    return null;
  }
}

export async function saveSession(session: Session): Promise<void> {
  cached = session;
  await storage.set(KEY, JSON.stringify(session));
}

export async function clearSession(): Promise<void> {
  cached = null;
  await storage.remove(KEY);
}
