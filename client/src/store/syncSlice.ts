import { createAsyncThunk, createSlice } from '@reduxjs/toolkit';
import { syncNow } from '../offline/sync';
import { pendingOperations, type QueuedOp } from '../offline/queue';

type SyncState = {
  pending: QueuedOp[];
  running: boolean;
  lastResult: { pushed: number; conflicts: number; pulled: number; refused: number } | null;
  error: string | null;
  lastSyncAt: string | null;
};

const initialState: SyncState = {
  pending: [],
  running: false,
  lastResult: null,
  error: null,
  lastSyncAt: null,
};

export const refreshPending = createAsyncThunk('sync/refreshPending', async () => pendingOperations());

export const runSync = createAsyncThunk('sync/run', async (_arg, { rejectWithValue }) => {
  try {
    const outcome = await syncNow();
    return outcome;
  } catch (error) {
    return rejectWithValue(error instanceof Error ? error.message : 'Sync failed.');
  }
});

const slice = createSlice({
  name: 'sync',
  initialState,
  reducers: {},
  extraReducers: (builder) => {
    builder
      .addCase(refreshPending.fulfilled, (state, action) => {
        state.pending = action.payload;
      })
      .addCase(runSync.pending, (state) => {
        state.running = true;
        state.error = null;
      })
      .addCase(runSync.fulfilled, (state, action) => {
        state.running = false;
        state.lastResult = {
          pushed: action.payload.pushed,
          conflicts: action.payload.conflicts,
          pulled: action.payload.pulled.length,
          refused: action.payload.refused.length,
        };
        state.lastSyncAt = new Date().toISOString();
      })
      .addCase(runSync.rejected, (state, action) => {
        state.running = false;
        state.error = (action.payload as string) ?? 'Sync failed.';
      });
  },
});

export default slice.reducer;
