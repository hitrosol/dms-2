import { ApiError, ApiErrorBody } from './types';

export interface AuditActor {
  id?: number;
  username?: string;
}

export interface AuditEntry {
  id: number;
  occurred_at: string;
  actor?: AuditActor;
  workspace_id?: number;
  document_id?: number;
  action: string;
  target_kind?: string;
  target_id?: number;
  metadata?: unknown;
  success: boolean;
}

export interface AuditListResponse {
  data: AuditEntry[];
  meta: { next_cursor: string };
}

export interface AuditListFilter {
  workspace_id?: number;
  document_id?: number;
  actor_user_id?: number;
  action?: string;
  action_prefix?: string;
  from?: string;        // ISO8601
  to?: string;
  cursor?: string;
  limit?: number;
}

function buildQuery(f: AuditListFilter): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) {
    if (v == null || v === '') continue;
    p.set(k, String(v));
  }
  return p.toString() ? '?' + p.toString() : '';
}

export async function listAudit(filter: AuditListFilter): Promise<AuditListResponse> {
  const res = await fetch('/api/v1/sp3/audit' + buildQuery(filter), {
    credentials: 'same-origin',
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error
      ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return json as AuditListResponse;
}
