import { ApiError, ApiErrorBody } from './types';

export interface AnalyticsScope {
  workspace_id?: number;
  from: string;
  to: string;
}

export interface Counts {
  total_active: number;
  by_type: Record<string, number>;
  by_status: Record<string, number>;
  ack_pending_total: number;
}

export interface DayCount { date: string; count: number }
export interface NamedCount { user_id: number; username: string; count: number }
export interface TopPendingDoc { doc_id: number; title: string; pending: number; eligible: number }
export interface WorkspaceAckRow { workspace_id: number; name: string; doc_count: number; rate: number }

export interface Workflow {
  avg_days_to_approval: number | null;
  approved_per_day: DayCount[];
  top_approvers: NamedCount[];
}

export interface Ack {
  workspace_avg_rate: number;
  top_pending_docs: TopPendingDoc[];
  per_workspace: WorkspaceAckRow[];
}

export interface Activity {
  per_day: DayCount[];
  by_category: Record<string, number>;
  top_contributors: NamedCount[];
}

export interface AnalyticsSummary {
  scope: AnalyticsScope;
  counts: Counts;
  workflow: Workflow;
  ack: Ack;
  activity: Activity;
}

export interface AnalyticsFilter {
  workspace_id?: number;
  from?: string;  // ISO8601
  to?: string;
}

function buildQuery(f: AnalyticsFilter): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) {
    if (v == null || v === '') continue;
    p.set(k, String(v));
  }
  return p.toString() ? '?' + p.toString() : '';
}

export async function getSummary(filter: AnalyticsFilter): Promise<AnalyticsSummary> {
  const res = await fetch('/api/v1/sp3/analytics/summary' + buildQuery(filter), {
    credentials: 'same-origin',
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error
      ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return json as AnalyticsSummary;
}
