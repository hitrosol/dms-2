import { ApiError, ApiErrorBody, ApiResponse } from './types';

export interface AckEntry {
  user_id: number;
  username: string;
  ack_at: string; // zero ("0001-01-01T00:00:00Z") for pending rows
}

export interface VersionBreakdown {
  snapshot_id: number;
  approved_at: string;
  approved_by_username?: string;
  ack_count: number;
  is_latest: boolean;
}

export interface AckStatus {
  latest_snapshot_id: number | null;
  latest_approved_at?: string;
  my_ack?: string;
  my_ack_snapshot_id?: number;
  total_eligible: number;
  ack_count: number;
  acknowledged: AckEntry[];
  pending: AckEntry[];
  versions: VersionBreakdown[];
}

async function call(method: 'GET' | 'POST' | 'DELETE', docId: number): Promise<AckStatus> {
  const res = await fetch(`/api/v1/sp3/document/${docId}/ack`, {
    method,
    credentials: 'same-origin',
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return (json as ApiResponse<AckStatus>).data;
}

export const fetchAckStatus = (docId: number) => call('GET', docId);
export const ackDocument = (docId: number) => call('POST', docId);
export const unackDocument = (docId: number) => call('DELETE', docId);
