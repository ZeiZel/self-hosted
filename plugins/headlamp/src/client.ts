export interface Session {
  environment: string;
  namespace: string;
  features: string[];
  permissions: string[];
}

export class SelfhostClient {
  async get<T>(path: string): Promise<T> {
    const response = await fetch(`/selfhost/api/v1${path}`, {
      credentials: 'same-origin',
      headers: { Accept: 'application/json' },
      cache: 'no-store',
    });
    if (!response.ok) throw new Error(`Selfhost API returned ${response.status}`);
    return response.json() as Promise<T>;
  }
  async post<T>(path: string, payload: unknown, key?: string): Promise<T> {
    const response = await fetch(`/selfhost/api/v1${path}`, {
      method: 'POST', credentials: 'same-origin', cache: 'no-store',
      headers: { 'Content-Type': 'application/json', 'X-Selfhost-Request': '1',
        ...(key ? { 'Idempotency-Key': key } : {}) },
      body: JSON.stringify(payload),
    });
    if (!response.ok) throw new Error(`Request failed (${response.status}). Refresh the plan before retrying a conflict.`);
    return response.json() as Promise<T>;
  }
  session(): Promise<Session> { return this.get('/session'); }
  catalog(): Promise<unknown> { return this.get('/catalog'); }
  operations(): Promise<unknown> { return this.get('/operations'); }
  cost(): Promise<unknown> { return this.get('/cost'); }
}
