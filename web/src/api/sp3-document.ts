import { api } from './client';
import type {
  Document,
  CreateDocumentInput,
  // collab additions:
  DocumentLoad, Snapshot, SnapshotSummary, CreateSnapshotInput,
} from '@/modules/sp3/documents/types';
import type {
  AvailableTransitions,
  TransitionResult,
  DocumentStatus,
} from '@/modules/sp3/documents/workflow/types';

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

export async function deleteDocument(id: number): Promise<void> {
  await api<void>(`/sp3/document/${id}`, { method: 'DELETE' });
}

// ─────────────────────────────────────────────────────────────────────────
// Collab refactor endpoints
// ─────────────────────────────────────────────────────────────────────────

export async function loadDocument(id: number): Promise<DocumentLoad> {
  return api<DocumentLoad>(`/sp3/document/${id}/load`);
}

export async function createSnapshot(id: number, body: CreateSnapshotInput): Promise<Snapshot> {
  return api<Snapshot>(`/sp3/document/${id}/snapshot`, {
    method: 'POST',
    body: JSON.stringify(body),
  });
}

export async function listSnapshots(id: number, limit = 50): Promise<SnapshotSummary[]> {
  return api<SnapshotSummary[]>(`/sp3/document/${id}/snapshot?limit=${limit}`);
}

export async function getSnapshot(documentId: number, snapshotId: number): Promise<Snapshot> {
  return api<Snapshot>(`/sp3/document/${documentId}/snapshot/${snapshotId}`);
}

export interface SnapshotDiff {
  snapshot: Snapshot;
  content_json: unknown;
}

export async function getSnapshotDiff(documentId: number, snapshotId: number): Promise<SnapshotDiff> {
  return api<SnapshotDiff>(`/sp3/document/${documentId}/snapshot/${snapshotId}/diff`);
}

/** Closest approved snapshot taken before this one (same document). Returns
 *  null when there is no earlier approved version. */
export async function getPrevApprovedSnapshot(
  documentId: number,
  snapshotId: number,
): Promise<Snapshot | null> {
  return api<Snapshot | null>(`/sp3/document/${documentId}/snapshot/${snapshotId}/prev-approved`);
}

export async function renameSnapshot(documentId: number, snapshotId: number, label: string | null): Promise<void> {
  await api<void>(`/sp3/document/${documentId}/snapshot/${snapshotId}`, {
    method: 'PATCH',
    body: JSON.stringify({ label }),
  });
}

export async function restoreSnapshot(documentId: number, snapshotId: number): Promise<Snapshot> {
  return api<Snapshot>(`/sp3/document/${documentId}/restore/${snapshotId}`, {
    method: 'POST',
    body: JSON.stringify({}),
  });
}

export async function getPublishedDocument(id: number): Promise<Snapshot> {
  return api<Snapshot>(`/sp3/document/${id}/published`);
}

export async function listPublishedHistory(id: number): Promise<SnapshotSummary[]> {
  return api<SnapshotSummary[]>(`/sp3/document/${id}/published/history`);
}

export async function getPublishedByID(documentId: number, snapshotId: number): Promise<Snapshot> {
  return api<Snapshot>(`/sp3/document/${documentId}/published/${snapshotId}`);
}

// ─────────────────────────────────────────────────────────────────────────
// Workflow endpoints
// ─────────────────────────────────────────────────────────────────────────

export async function fetchTransitions(docID: number): Promise<AvailableTransitions> {
  return api<AvailableTransitions>(`/sp3/document/${docID}/transitions`);
}

export async function postTransition(
  docID: number,
  to: DocumentStatus,
  note: string,
): Promise<TransitionResult> {
  return api<TransitionResult>(`/sp3/document/${docID}/transition`, {
    method: 'POST',
    body: JSON.stringify({ to, note }),
  });
}
