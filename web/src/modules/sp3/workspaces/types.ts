export interface Workspace {
  id: number;
  name: string;
  slug: string;
  description?: string | null;
  numbering_pattern: string;
  dept_code?: string | null;
  numbering_used: boolean;
  settings?: unknown;
  is_favorite: boolean;
  member_count: number;
  created_at: string;
  created_by?: number | null;
  updated_at: string;
  updated_by?: number | null;
}

export interface WorkspaceMember {
  workspace_id: number;
  user_id: number;
  username: string;
  full_name: string;
  added_at: string;
  added_by?: number;
}

export type WorkspaceRole = 'drafter' | 'reviewer' | 'approver' | 'admin_sp3' | 'user';
export type PrincipalType = 'user' | 'team';

export interface RoleAssignment {
  id: number;
  workspace_id: number;
  role: WorkspaceRole;
  principal_type: PrincipalType;
  principal_id: number;
  principal_name: string;
  principal_username?: string;
  granted_at: string;
  granted_by?: number;
}

export interface ResolvedRoles {
  workspace_id: number;
  user_id: number;
  roles: WorkspaceRole[];
}

export interface Team {
  id: number;
  workspace_id: number;
  name: string;
  description?: string;
  created_at: string;
  created_by?: number;
  updated_at: string;
  updated_by?: number;
}

export interface TeamMember {
  team_id: number;
  user_id: number;
  added_at: string;
  added_by?: number;
}

export interface CreateWorkspaceInput {
  name: string;
  slug: string;
  description?: string;
  numbering_pattern?: string;
  dept_code?: string;
}

export interface UpdateWorkspaceInput {
  name?: string;
  description?: string;
  numbering_pattern?: string;
  dept_code?: string;
}
