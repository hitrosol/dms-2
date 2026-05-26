import { api } from './client';

export interface ForMeMention {
  id: number;
  comment_id?: number;
  source_type: 'comment' | 'document';
  mentioned_by_username?: string;
  snippet: string;
  created_at: string;
  seen_at: string | null;
}

export async function listMentionsForMe(docId: number, unseenOnly = false): Promise<ForMeMention[]> {
  const path = `/sp3/document/${docId}/mentions/me${unseenOnly ? '?unseen=true' : ''}`;
  return (await api<ForMeMention[]>(path)) ?? [];
}

export async function markMentionSeen(mentionId: number): Promise<void> {
  await api<void>(`/sp3/mentions/${mentionId}/seen`, { method: 'POST' });
}
