import type {
  AppliedOp,
  Inspection,
  Photo,
  PullResult,
  PushRequest,
  PushResult,
  Session,
  Site,
  SiteCompliance,
  Template,
  User,
} from './types';
import { clearSession, loadSession, saveSession } from './session';

// The API URL is baked in at build time. On a device, localhost is the device,
// so it has to be the machine running the API.
const BASE_URL = process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:8080';

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly field?: string,
  ) {
    super(message);
  }
}

type RequestOptions = {
  method?: string;
  body?: unknown;
  form?: FormData;
  retry?: boolean;
};

export class ApiClient {
  private session: Session | null = null;

  async restore(): Promise<Session | null> {
    this.session = await loadSession();
    return this.session;
  }

  get currentSession(): Session | null {
    return this.session;
  }

  get userId(): string | null {
    return this.session?.user.id ?? null;
  }

  async register(email: string, displayName: string, password: string): Promise<Session> {
    return this.persist(await this.send<Session>('/v1/auth/register', {
      method: 'POST',
      body: { email, display_name: displayName, password },
    }));
  }

  async login(email: string, password: string): Promise<Session> {
    return this.persist(await this.send<Session>('/v1/auth/login', {
      method: 'POST',
      body: { email, password },
    }));
  }

  async logout(): Promise<void> {
    if (this.session) {
      try {
        await this.send('/v1/auth/logout', {
          method: 'POST',
          body: { refresh_token: this.session.refresh_token },
          retry: false,
        });
      } catch {
        // Signing out locally must work even with no network.
      }
    }
    this.session = null;
    await clearSession();
  }

  async me(): Promise<User> {
    return this.send<User>('/v1/me');
  }

  async listSites(): Promise<Site[]> {
    const body = await this.send<{ sites: Site[] }>('/v1/sites');
    return body.sites ?? [];
  }

  async getTemplate(key: string, version?: number): Promise<Template> {
    const query = version ? `?version=${version}` : '';
    return this.send<Template>(`/v1/templates/${encodeURIComponent(key)}${query}`);
  }

  async listInspections(params: { siteId?: string; status?: string } = {}): Promise<Inspection[]> {
    const query = new URLSearchParams();
    if (params.siteId) query.set('site_id', params.siteId);
    if (params.status) query.set('status', params.status);
    const suffix = query.toString() ? `?${query.toString()}` : '';
    const body = await this.send<{ inspections: Inspection[] }>(`/v1/inspections${suffix}`);
    return body.inspections ?? [];
  }

  async getInspection(id: string): Promise<Inspection> {
    return this.send<Inspection>(`/v1/inspections/${encodeURIComponent(id)}`);
  }

  async push(request: PushRequest): Promise<PushResult> {
    return this.send<PushResult>('/v1/sync/push', { method: 'POST', body: request });
  }

  async pull(since: number, limit = 100): Promise<PullResult> {
    return this.send<PullResult>(`/v1/sync/pull?since=${since}&limit=${limit}`);
  }

  async uploadPhoto(inspectionId: string, fieldKey: string, photo: { uri: string; name: string; type: string }): Promise<Photo> {
    const form = new FormData();
    form.append('field_key', fieldKey);
    form.append('photo', { uri: photo.uri, name: photo.name, type: photo.type } as unknown as Blob);
    return this.send<Photo>(`/v1/inspections/${encodeURIComponent(inspectionId)}/photos`, {
      method: 'POST',
      form,
    });
  }

  async siteCompliance(since?: string): Promise<SiteCompliance[]> {
    const suffix = since ? `?since=${encodeURIComponent(since)}` : '';
    const body = await this.send<{ sites: SiteCompliance[] }>(`/v1/reports/site-compliance${suffix}`);
    return body.sites ?? [];
  }

  private async persist(session: Session): Promise<Session> {
    this.session = session;
    await saveSession(session);
    return session;
  }

  private async refresh(): Promise<boolean> {
    const current = this.session;
    if (!current) return false;
    try {
      const refreshed = await this.send<Session>('/v1/auth/refresh', {
        method: 'POST',
        body: { refresh_token: current.refresh_token },
        retry: false,
      });
      await this.persist(refreshed);
      return true;
    } catch {
      this.session = null;
      await clearSession();
      return false;
    }
  }

  private async send<T>(path: string, options: RequestOptions = {}): Promise<T> {
    const headers: Record<string, string> = { Accept: 'application/json' };
    if (this.session) headers.Authorization = `Bearer ${this.session.access_token}`;
    if (options.body !== undefined) headers['Content-Type'] = 'application/json';

    const response = await fetch(`${BASE_URL}${path}`, {
      method: options.method ?? 'GET',
      headers,
      body: options.form ?? (options.body !== undefined ? JSON.stringify(options.body) : undefined),
    });

    // An expired access token is the normal case after a day in the field: the
    // refresh token is exchanged and the request is replayed once.
    if (response.status === 401 && options.retry !== false && this.session) {
      if (await this.refresh()) {
        return this.send<T>(path, { ...options, retry: false });
      }
    }

    if (response.status === 204) return undefined as T;

    const payload = await response.json().catch(() => null);
    if (!response.ok) {
      const error = (payload as { error?: { code: string; message: string; field?: string } } | null)?.error;
      throw new ApiError(response.status, error?.code ?? 'unknown', error?.message ?? 'Request failed.', error?.field);
    }
    return payload as T;
  }
}

export const api = new ApiClient();

export type { AppliedOp };
