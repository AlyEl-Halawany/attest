import { createAsyncThunk, createSlice } from '@reduxjs/toolkit';
import { ApiError, api } from '../api/client';
import type { User } from '../api/types';

type AuthState = {
  user: User | null;
  status: 'unknown' | 'signedOut' | 'signedIn';
  error: string | null;
  busy: boolean;
};

const initialState: AuthState = { user: null, status: 'unknown', error: null, busy: false };

export const restoreSession = createAsyncThunk('auth/restore', async () => {
  const session = await api.restore();
  return session?.user ?? null;
});

export const signIn = createAsyncThunk(
  'auth/signIn',
  async (credentials: { email: string; password: string }, { rejectWithValue }) => {
    try {
      const session = await api.login(credentials.email, credentials.password);
      return session.user;
    } catch (error) {
      return rejectWithValue(error instanceof ApiError ? error.message : 'Could not sign in.');
    }
  },
);

export const signOut = createAsyncThunk('auth/signOut', async () => {
  await api.logout();
});

const slice = createSlice({
  name: 'auth',
  initialState,
  reducers: {},
  extraReducers: (builder) => {
    builder
      .addCase(restoreSession.fulfilled, (state, action) => {
        state.user = action.payload;
        state.status = action.payload ? 'signedIn' : 'signedOut';
      })
      .addCase(restoreSession.rejected, (state) => {
        state.status = 'signedOut';
      })
      .addCase(signIn.pending, (state) => {
        state.busy = true;
        state.error = null;
      })
      .addCase(signIn.fulfilled, (state, action) => {
        state.busy = false;
        state.user = action.payload;
        state.status = 'signedIn';
      })
      .addCase(signIn.rejected, (state, action) => {
        state.busy = false;
        state.error = (action.payload as string) ?? 'Could not sign in.';
      })
      .addCase(signOut.fulfilled, (state) => {
        state.user = null;
        state.status = 'signedOut';
      });
  },
});

export default slice.reducer;
