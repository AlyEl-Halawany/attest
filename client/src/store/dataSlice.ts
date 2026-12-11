import { createAsyncThunk, createSlice } from '@reduxjs/toolkit';
import { api } from '../api/client';
import type { Inspection, Site, Template } from '../api/types';
import { cacheTemplate, cachedTemplate, drafts, saveDraft } from '../offline/queue';

type DataState = {
  sites: Site[];
  inspections: Inspection[];
  drafts: Record<string, Inspection>;
  templates: Record<string, Template>;
  loading: boolean;
  error: string | null;
};

const initialState: DataState = {
  sites: [],
  inspections: [],
  drafts: {},
  templates: {},
  loading: false,
  error: null,
};

// loadCatalogue fetches what a technician needs before leaving signal: the
// sites, their form versions, and the inspections already on the server. The
// templates are cached, so the form renders on site with no network.
export const loadCatalogue = createAsyncThunk('data/loadCatalogue', async () => {
  const [sites, inspections] = await Promise.all([api.listSites(), api.listInspections()]);
  const templates: Record<string, Template> = {};
  for (const site of sites) {
    const cached = await cachedTemplate(site.template_key, 1);
    if (cached) {
      templates[`${cached.key}@${cached.version}`] = cached;
      continue;
    }
    try {
      const latest = await api.getTemplate(site.template_key);
      await cacheTemplate(latest);
      templates[`${latest.key}@${latest.version}`] = latest;
    } catch {
      // A site whose form cannot be fetched still lists; starting an
      // inspection for it will report the missing form.
    }
  }
  return { sites, inspections, templates, drafts: await drafts() };
});

export const loadTemplate = createAsyncThunk(
  'data/loadTemplate',
  async (args: { key: string; version: number }) => {
    const cached = await cachedTemplate(args.key, args.version);
    if (cached) return cached;
    const template = await api.getTemplate(args.key, args.version);
    await cacheTemplate(template);
    return template;
  },
);

export const persistDraft = createAsyncThunk('data/persistDraft', async (inspection: Inspection) => {
  await saveDraft(inspection);
  return inspection;
});

const slice = createSlice({
  name: 'data',
  initialState,
  reducers: {},
  extraReducers: (builder) => {
    builder
      .addCase(loadCatalogue.pending, (state) => {
        state.loading = true;
        state.error = null;
      })
      .addCase(loadCatalogue.fulfilled, (state, action) => {
        state.loading = false;
        state.sites = action.payload.sites;
        state.inspections = action.payload.inspections;
        state.templates = { ...state.templates, ...action.payload.templates };
        state.drafts = action.payload.drafts;
      })
      .addCase(loadCatalogue.rejected, (state, action) => {
        state.loading = false;
        state.error = action.error.message ?? 'Could not load the catalogue.';
      })
      .addCase(loadTemplate.fulfilled, (state, action) => {
        state.templates[`${action.payload.key}@${action.payload.version}`] = action.payload;
      })
      .addCase(persistDraft.fulfilled, (state, action) => {
        state.drafts[action.payload.id] = action.payload;
      });
  },
});

export default slice.reducer;
