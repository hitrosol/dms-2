import { ApiError, ApiErrorBody, ApiResponse } from './types';

export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`/api/v1${path}`, {
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', ...(init?.headers ?? {}) },
    ...init,
  });
  if (res.status === 204) return undefined as T;
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return (json as ApiResponse<T>).data;
}
