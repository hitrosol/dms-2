import { api } from './client';
import type { Comment, CreateCommentInput, UpdateCommentInput } from '@/modules/sp3/documents/comments/types';

export async function listComments(docId: number): Promise<Comment[]> {
  return api<Comment[]>(`/sp3/document/${docId}/comment`);
}

export async function createComment(docId: number, input: CreateCommentInput): Promise<Comment> {
  return api<Comment>(`/sp3/document/${docId}/comment`, {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function updateComment(commentId: number, input: UpdateCommentInput): Promise<Comment> {
  return api<Comment>(`/sp3/comment/${commentId}`, {
    method: 'PATCH',
    body: JSON.stringify(input),
  });
}

export async function deleteComment(commentId: number, opts?: { hard?: boolean }): Promise<void> {
  const qs = opts?.hard ? '?hard=true' : '';
  await api<void>(`/sp3/comment/${commentId}${qs}`, { method: 'DELETE' });
}

export async function toggleReaction(commentId: number, emoji: string): Promise<{ added: boolean }> {
  return api<{ added: boolean }>(`/sp3/comment/${commentId}/reaction`, {
    method: 'POST',
    body: JSON.stringify({ emoji }),
  });
}
