import { ApiError, ApiErrorBody } from './types';

export interface SearchHit {
  document_id: number;
  title: string;
  type: string;
  document_number: string | null;
  status: string;
  snippet: string;
  has_pdf: boolean;
  rank: number;
  // Present on global search hits so the UI can show workspace context.
  workspace_id?: number;
  workspace_name?: string;
}

export async function searchWorkspace(workspaceId: number, q: string, opts: { type?: string; limit?: number } = {}): Promise<SearchHit[]> {
  const params = new URLSearchParams({ q });
  if (opts.type) params.set('type', opts.type);
  if (opts.limit) params.set('limit', String(opts.limit));
  const res = await fetch(`/api/v1/sp3/workspace/${workspaceId}/search?${params}`, {
    credentials: 'same-origin',
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error
      ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return (json as { data: SearchHit[] }).data ?? [];
}

export interface GlobalSearchFilters {
  type?: string;
  workspace?: number;
  status?: string;
  limit?: number;
}

export async function searchAll(q: string, opts: GlobalSearchFilters = {}): Promise<SearchHit[]> {
  const params = new URLSearchParams({ q });
  if (opts.type) params.set('type', opts.type);
  if (opts.workspace) params.set('workspace', String(opts.workspace));
  if (opts.status) params.set('status', opts.status);
  if (opts.limit) params.set('limit', String(opts.limit));
  const res = await fetch(`/api/v1/sp3/search?${params}`, {
    credentials: 'same-origin',
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error
      ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return (json as { data: SearchHit[] }).data ?? [];
}
