import { useQuery } from '@tanstack/react-query';
import { api } from '@/api/client';

interface ResolvedRoles {
  workspace_id: number;
  user_id: number;
  roles: string[];
}

async function fetchResolvedRoles(workspaceId: number, userId: number): Promise<ResolvedRoles> {
  return api<ResolvedRoles>(`/sp3/workspace/${workspaceId}/role/resolve/${userId}`);
}

export function useResolvedRoles(workspaceId: number, userId: number | undefined) {
  const enabled = !Number.isNaN(workspaceId) && workspaceId > 0 && userId != null;
  return useQuery({
    queryKey: ['sp3-roles-resolved', workspaceId, userId ?? -1],
    queryFn: () => fetchResolvedRoles(workspaceId, userId!),
    enabled,
  });
}

const WRITE_ROLES = new Set(['drafter', 'admin_sp3']);
const READ_ROLES = new Set(['user', 'drafter', 'reviewer', 'approver', 'admin_sp3']);
const DELETE_ROLES = new Set(['admin_sp3']);

export function canRead(roles: string[] | undefined): boolean {
  if (!roles) return false;
  return roles.some((r) => READ_ROLES.has(r));
}

export function canWrite(roles: string[] | undefined): boolean {
  if (!roles) return false;
  return roles.some((r) => WRITE_ROLES.has(r));
}

export function canDelete(roles: string[] | undefined, creatorId: number | null | undefined, currentUserId: number | undefined): boolean {
  if (!roles) return false;
  if (roles.some((r) => DELETE_ROLES.has(r))) return true;
  return creatorId != null && currentUserId != null && creatorId === currentUserId;
}
