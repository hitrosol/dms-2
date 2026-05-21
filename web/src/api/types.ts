export type ApiResponse<T> = { data: T; meta?: Record<string, any> };
export type ApiErrorBody = { code: string; message: string; fields?: Record<string, string[]>; trace_id?: string };

export class ApiError extends Error {
  constructor(public status: number, public body: ApiErrorBody) {
    super(`${body.code}: ${body.message}`);
  }
}

export type CurrentUser = { id: number; username: string; full_name?: string };
export type Permission = { code: string; module: string; resource: string; action: string };
export type MenuNode = {
  id: number; module: string; code: string;
  label: string; icon?: string; route?: string;
  is_app: boolean; sequence: number;
  children?: MenuNode[];
};
