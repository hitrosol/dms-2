import { api } from './client';

export async function favoriteWorkspace(workspaceId: number): Promise<void> {
  await api<void>(`/sp3/workspace/${workspaceId}/favorite`, { method: 'POST' });
}

export async function unfavoriteWorkspace(workspaceId: number): Promise<void> {
  await api<void>(`/sp3/workspace/${workspaceId}/favorite`, { method: 'DELETE' });
}

export async function favoriteDocument(documentId: number): Promise<void> {
  await api<void>(`/sp3/document/${documentId}/favorite`, { method: 'POST' });
}

export async function unfavoriteDocument(documentId: number): Promise<void> {
  await api<void>(`/sp3/document/${documentId}/favorite`, { method: 'DELETE' });
}
