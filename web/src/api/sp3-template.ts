import { ApiError, ApiErrorBody, ApiResponse } from './types';

export type TemplateType = 'kebijakan' | 'sop' | 'juknis';

export interface Template {
  id: number;
  workspace_id?: number | null; // null/absent = system template
  name: string;
  type: TemplateType;
  body_json: unknown; // TipTap doc JSON
  created_by?: number | null;
  created_at: string;
  updated_at: string;
}

export interface TemplateCreateInput {
  name: string;
  type: TemplateType;
  body_json: unknown;
}

export interface TemplateUpdateInput {
  name?: string;
  type?: TemplateType;
  body_json?: unknown;
}

async function request<T>(method: string, url: string, body?: unknown): Promise<T> {
  const init: RequestInit = {
    method,
    credentials: 'same-origin',
  };
  if (body !== undefined) {
    init.headers = { 'Content-Type': 'application/json' };
    init.body = JSON.stringify(body);
  }
  const res = await fetch(url, init);
  if (res.status === 204) return undefined as T;
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const errBody = (json as { error: ApiErrorBody }).error ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, errBody);
  }
  return (json as ApiResponse<T>).data;
}

/** List templates available to a workspace (system + workspace's own). */
export function listTemplates(workspaceId: number, type?: TemplateType): Promise<Template[]> {
  const q = type ? `?type=${encodeURIComponent(type)}` : '';
  return request<Template[]>('GET', `/api/v1/sp3/workspace/${workspaceId}/template${q}`);
}

export function getTemplate(workspaceId: number, tplId: number): Promise<Template> {
  return request<Template>('GET', `/api/v1/sp3/workspace/${workspaceId}/template/${tplId}`);
}

export function createTemplate(workspaceId: number, input: TemplateCreateInput): Promise<Template> {
  return request<Template>('POST', `/api/v1/sp3/workspace/${workspaceId}/template`, input);
}

export function updateTemplate(
  workspaceId: number,
  tplId: number,
  input: TemplateUpdateInput,
): Promise<Template> {
  return request<Template>('PATCH', `/api/v1/sp3/workspace/${workspaceId}/template/${tplId}`, input);
}

export async function deleteTemplate(workspaceId: number, tplId: number): Promise<void> {
  await request<void>('DELETE', `/api/v1/sp3/workspace/${workspaceId}/template/${tplId}`);
}

export const isSystemTemplate = (t: Template) => t.workspace_id == null;
