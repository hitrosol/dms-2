import { api } from './client';
import type {
  Document, Revision, RevisionSummary,
  CreateDocumentInput, UpdateDocumentInput,
} from '@/modules/sp3/documents/types';

export async function fetchDocumentsInWorkspace(workspaceId: number): Promise<Document[]> {
  return api<Document[]>(`/sp3/workspace/${workspaceId}/document`);
}

export async function fetchDocument(id: number): Promise<Document> {
  return api<Document>(`/sp3/document/${id}`);
}

export async function createDocument(workspaceId: number, input: CreateDocumentInput): Promise<Document> {
  return api<Document>(`/sp3/workspace/${workspaceId}/document`, {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function updateDocument(id: number, input: UpdateDocumentInput): Promise<Document> {
  return api<Document>(`/sp3/document/${id}`, {
    method: 'PATCH',
    body: JSON.stringify(input),
  });
}

export async function deleteDocument(id: number): Promise<void> {
  await api<void>(`/sp3/document/${id}`, { method: 'DELETE' });
}

export async function fetchRevisions(documentId: number, limit = 50): Promise<RevisionSummary[]> {
  return api<RevisionSummary[]>(`/sp3/document/${documentId}/revision?limit=${limit}`);
}

export async function fetchRevision(documentId: number, revisionId: number): Promise<Revision> {
  return api<Revision>(`/sp3/document/${documentId}/revision/${revisionId}`);
}

// sendBeacon for best-effort flush on unload. Returns true if the beacon was
// queued, false if the browser rejected it (over size, no support, etc.).
export function beaconUpdate(documentId: number, input: UpdateDocumentInput): boolean {
  if (typeof navigator === 'undefined' || !navigator.sendBeacon) return false;
  const blob = new Blob([JSON.stringify(input)], { type: 'application/json' });
  return navigator.sendBeacon(`/api/v1/sp3/document/${documentId}`, blob);
}
