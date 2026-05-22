import { api } from "./client";
import type {
  Workspace,
  WorkspaceMember,
  RoleAssignment,
  ResolvedRoles,
  CreateWorkspaceInput,
  UpdateWorkspaceInput,
} from "../modules/sp3/workspaces/types";

const base = "/sp3/workspace";

export async function fetchWorkspaces(): Promise<Workspace[]> {
  return api<Workspace[]>(base);
}
export async function fetchWorkspace(id: number): Promise<Workspace> {
  return api<Workspace>(`${base}/${id}`);
}
export async function createWorkspace(data: CreateWorkspaceInput): Promise<Workspace> {
  return api<Workspace>(base, { method: "POST", body: JSON.stringify(data) });
}
export async function updateWorkspace(id: number, data: UpdateWorkspaceInput): Promise<Workspace> {
  return api<Workspace>(`${base}/${id}`, { method: "PATCH", body: JSON.stringify(data) });
}
export async function deleteWorkspace(id: number): Promise<void> {
  await api<void>(`${base}/${id}`, { method: "DELETE" });
}

export async function fetchMembers(workspaceId: number): Promise<WorkspaceMember[]> {
  return api<WorkspaceMember[]>(`${base}/${workspaceId}/member`);
}
export async function addMember(workspaceId: number, userId: number): Promise<void> {
  await api<void>(`${base}/${workspaceId}/member`, {
    method: "POST", body: JSON.stringify({ user_id: userId }),
  });
}
export async function removeMember(workspaceId: number, userId: number): Promise<void> {
  await api<void>(`${base}/${workspaceId}/member/${userId}`, { method: "DELETE" });
}

export async function fetchRoleAssignments(workspaceId: number): Promise<RoleAssignment[]> {
  return api<RoleAssignment[]>(`${base}/${workspaceId}/role`);
}
export async function grantRole(workspaceId: number, role: string,
  principalType: string, principalId: number): Promise<RoleAssignment> {
  return api<RoleAssignment>(`${base}/${workspaceId}/role`, {
    method: "POST",
    body: JSON.stringify({ role, principal_type: principalType, principal_id: principalId }),
  });
}
export async function revokeRole(workspaceId: number, assignmentId: number): Promise<void> {
  await api<void>(`${base}/${workspaceId}/role/${assignmentId}`, { method: "DELETE" });
}
export async function resolveUserRoles(workspaceId: number, userId: number): Promise<ResolvedRoles> {
  return api<ResolvedRoles>(`${base}/${workspaceId}/role/resolve/${userId}`);
}
