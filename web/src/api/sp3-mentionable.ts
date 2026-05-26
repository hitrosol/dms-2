import { api } from './client';

export interface MentionableUser {
  user_id: number;
  username: string;
  full_name: string;
}

export async function listMentionable(workspaceId: number, q: string): Promise<MentionableUser[]> {
  const path = `/sp3/workspace/${workspaceId}/mentionable?q=${encodeURIComponent(q)}`;
  return (await api<MentionableUser[]>(path)) ?? [];
}
