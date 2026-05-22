import { api } from "./client";
import type { Team, TeamMember } from "../modules/sp3/workspaces/types";

const base = (wsId: number) => `/sp3/workspace/${wsId}/team`;

export async function fetchTeams(workspaceId: number): Promise<Team[]> {
  return api<Team[]>(base(workspaceId));
}
export async function createTeam(workspaceId: number, name: string, description?: string): Promise<Team> {
  return api<Team>(base(workspaceId), {
    method: "POST", body: JSON.stringify({ name, description }),
  });
}
export async function deleteTeam(workspaceId: number, teamId: number): Promise<void> {
  await api<void>(`${base(workspaceId)}/${teamId}`, { method: "DELETE" });
}
export async function fetchTeamMembers(workspaceId: number, teamId: number): Promise<TeamMember[]> {
  return api<TeamMember[]>(`${base(workspaceId)}/${teamId}/member`);
}
export async function addTeamMember(workspaceId: number, teamId: number, userId: number): Promise<void> {
  await api<void>(`${base(workspaceId)}/${teamId}/member`, {
    method: "POST", body: JSON.stringify({ user_id: userId }),
  });
}
export async function removeTeamMember(workspaceId: number, teamId: number, userId: number): Promise<void> {
  await api<void>(`${base(workspaceId)}/${teamId}/member/${userId}`, { method: "DELETE" });
}
