import { ApiError, ApiErrorBody } from './types';

export type ImportStatus = 'pending' | 'processing' | 'completed' | 'failed';

export interface ImportRow {
  document_id: number;
  pdf_size_bytes: number;
  pdf_page_count: number | null;
  ocr_status: ImportStatus;
  ocr_provider: string | null;
  ocr_started_at: string | null;
  ocr_completed_at: string | null;
  ocr_error: string | null;
  pages_text_only: number | null;
  pages_ocr: number | null;
  ocr_attempts: number;
  requested_final_status: 'draft' | 'approved' | null;
  uploaded_by: number | null;
  created_at: string;
  updated_at: string;
}

export interface ImportListRow extends ImportRow {
  workspace_id: number;
  title: string;
  type: string;
}

export interface UploadMetadataItem {
  filename: string;
  title: string;
  type: 'kebijakan' | 'sop' | 'juknis';
  requested_final_status: 'draft' | 'approved';
}

export interface UploadResultItem {
  filename: string;
  document_id?: number;
  ocr_status?: ImportStatus;
  error?: string;
}

async function jsonOrThrow<T>(res: Response): Promise<T> {
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error
      ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return json as T;
}

export async function uploadImports(workspaceId: number, files: File[], metadata: UploadMetadataItem[]): Promise<UploadResultItem[]> {
  const form = new FormData();
  files.forEach((f) => form.append('files', f));
  form.append('metadata', JSON.stringify(metadata));
  const res = await fetch(`/api/v1/sp3/workspace/${workspaceId}/import`, {
    method: 'POST',
    credentials: 'same-origin',
    body: form,
  });
  const body = await jsonOrThrow<{ data: UploadResultItem[] }>(res);
  return body.data;
}

export async function listImports(workspaceId: number, limit = 50): Promise<ImportListRow[]> {
  const res = await fetch(`/api/v1/sp3/workspace/${workspaceId}/import?limit=${limit}`, {
    credentials: 'same-origin',
  });
  const body = await jsonOrThrow<{ data: ImportListRow[] }>(res);
  return body.data ?? [];
}

export async function getImport(workspaceId: number, documentId: number): Promise<ImportRow | null> {
  const res = await fetch(`/api/v1/sp3/workspace/${workspaceId}/import/${documentId}`, {
    credentials: 'same-origin',
  });
  if (res.status === 404) return null;
  const body = await jsonOrThrow<{ data: ImportRow }>(res);
  return body.data;
}

export async function retryImport(workspaceId: number, documentId: number): Promise<void> {
  const res = await fetch(`/api/v1/sp3/workspace/${workspaceId}/import/${documentId}/retry`, {
    method: 'POST',
    credentials: 'same-origin',
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    const err = (body as { error: ApiErrorBody }).error ?? { code: 'UNKNOWN', message: 'failed' };
    throw new ApiError(res.status, err);
  }
}

export function importFileURL(documentId: number): string {
  return `/api/v1/sp3/import/${documentId}/file`;
}
