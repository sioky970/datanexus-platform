export interface BrowserStatus {
  container: string;
  state: string;
  health: string;
  vncUrl: string;
  cdpUrl: string;
}

export interface DeviceState {
  deviceId: string;
  bound: boolean;
  owner?: string;
  cloudBaseUrl: string;
}

export interface PageState {
  url: string;
  title: string;
}

export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
  });
  if (!response.ok) {
    const text = await response.text();
    throw new Error(text || `HTTP ${response.status}`);
  }
  return (await response.json()) as T;
}

export function getDevice(): Promise<DeviceState> {
  return api<DeviceState>('/api/local/device');
}

export function getBrowser(): Promise<BrowserStatus> {
  return api<BrowserStatus>('/api/local/browser');
}

export function browserAction(
  action: 'start' | 'stop' | 'restart',
): Promise<BrowserStatus> {
  return api<BrowserStatus>(`/api/local/browser/${action}`, { method: 'POST' });
}

export function getPageState(): Promise<PageState> {
  return api<PageState>('/api/local/browser/state');
}

export function navigateBrowser(url: string): Promise<{ ok: boolean }> {
  return api<{ ok: boolean }>('/api/local/browser/navigate', {
    method: 'POST',
    body: JSON.stringify({ url }),
  });
}

export function browserPageCommand(
  action: 'back' | 'forward' | 'reload',
): Promise<{ ok: boolean }> {
  return api<{ ok: boolean }>(`/api/local/browser/${action}`, { method: 'POST' });
}

export interface CookieProfile {
  id: number;
  name: string;
  platform: string;
  cookieCount: number;
  createdAt: number;
  updatedAt: number;
  lastUsedAt?: number;
}

export interface CookieProfileList {
  profiles: CookieProfile[];
  activeId: number;
}

export function listProfiles(): Promise<CookieProfileList> {
  return api<CookieProfileList>('/api/local/profiles');
}

export function captureProfile(name: string, platform = 'jd'): Promise<CookieProfile> {
  return api<CookieProfile>('/api/local/profiles', {
    method: 'POST',
    body: JSON.stringify({ name, platform }),
  });
}

export function switchProfile(
  id: number,
): Promise<{ ok: boolean; profile: CookieProfile }> {
  return api<{ ok: boolean; profile: CookieProfile }>(
    `/api/local/profiles/${id}/switch`,
    { method: 'POST' },
  );
}

export function refreshProfile(id: number): Promise<CookieProfile> {
  return api<CookieProfile>(`/api/local/profiles/${id}/capture`, { method: 'POST' });
}

export function deleteProfile(id: number): Promise<{ ok: boolean }> {
  return api<{ ok: boolean }>(`/api/local/profiles/${id}`, { method: 'DELETE' });
}

export function clearBrowserCookies(): Promise<{ ok: boolean }> {
  return api<{ ok: boolean }>('/api/local/profiles/clear', { method: 'POST' });
}
