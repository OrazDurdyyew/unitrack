import createClient from 'openapi-fetch';

import { env } from '@/shared/config';

import type { paths } from './schema';

// Единственный HTTP-клиент приложения. Типы — из api/openapi.yaml (schema.d.ts генерируется `task gen`).
// credentials: 'include' нужен для httpOnly cookie refresh-токена.
export const api = createClient<paths>({
  baseUrl: env.apiBaseUrl,
  credentials: 'include',
});

let tokenGetter: (() => string | null) | null = null;

export function setAuthTokenGetter(getter: () => string | null): void {
  tokenGetter = getter;
}

export async function requestJson<T>(
  path: string,
  options: { method?: 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE'; body?: unknown } = {},
): Promise<T> {
  const headers: Record<string, string> = {};
  const token = tokenGetter?.();
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }
  const init: RequestInit = {
    method: options.method ?? 'GET',
    credentials: 'include',
    headers,
  };
  if (options.body !== undefined) {
    init.body = JSON.stringify(options.body);
  }
  const res = await fetch(`${env.apiBaseUrl}${path}`, init);
  if (!res.ok) {
    throw new Error(`api_error:${String(res.status)}`);
  }
  if (res.status === 204) {
    return undefined as T;
  }
  return (await res.json()) as T;
}

export async function downloadBinary(path: string, filename: string): Promise<void> {
  const headers: Record<string, string> = {};
  const token = tokenGetter?.();
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }
  const res = await fetch(`${env.apiBaseUrl}${path}`, {
    method: 'GET',
    credentials: 'include',
    headers,
  });
  if (!res.ok) {
    throw new Error(`download_failed:${String(res.status)}`);
  }
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

export async function postFormData<T>(path: string, formData: FormData): Promise<T> {
  const headers: Record<string, string> = {};
  const token = tokenGetter?.();
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }
  const res = await fetch(`${env.apiBaseUrl}${path}`, {
    method: 'POST',
    credentials: 'include',
    headers,
    body: formData,
  });
  if (!res.ok) {
    throw new Error(`upload_failed:${String(res.status)}`);
  }
  return (await res.json()) as T;
}
