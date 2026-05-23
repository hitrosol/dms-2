export type DocumentType = 'kebijakan' | 'sop' | 'juknis';
export type DocumentStatus = 'draft' | 'in_review' | 'pending_approval' | 'approved' | 'archived';
export type SaveType = 'autosave' | 'manual';

export interface Document {
  id: number;
  workspace_id: number;
  title: string;
  type: DocumentType;
  document_number?: string | null;
  status: DocumentStatus;
  working_content: unknown;  // TipTap JSON
  created_at: string;
  created_by?: number | null;
  updated_at: string;
  updated_by?: number | null;
}

export interface RevisionSummary {
  id: number;
  document_id: number;
  saved_by: number;
  saved_at: string;
  save_type: SaveType | 'transition';
  workflow_status: DocumentStatus;
}

export interface Revision extends RevisionSummary {
  content: unknown;
}

export interface CreateDocumentInput {
  title: string;
  type: DocumentType;
}

export interface UpdateDocumentInput {
  title?: string;
  content?: unknown;
  save_type?: SaveType;
}

// ─────────────────────────────────────────────────────────────────────────
// Collab refactor additions — load + snapshot + published shapes.
// Old Revision / RevisionSummary kept for now; will be removed once
// the editor refactor lands (Phase 5).
// ─────────────────────────────────────────────────────────────────────────

export interface DocumentLoad {
  document: Document;
  /** Base64-encoded Yjs state binary; pass to Y.applyUpdate after base64 decode. */
  yjs_state: string;
}

export interface SnapshotSummary {
  id: number;
  taken_by: number;
  taken_at: string;
  kind: "manual" | "transition" | "auto";
  label?: string;
  workflow_status: string;
}

export interface Snapshot extends SnapshotSummary {
  document_id: number;
  /** Base64-encoded Yjs state binary. */
  yjs_state?: string;
  /** Materialized TipTap JSON for rendering without Yjs runtime. */
  content_json: unknown;
  last_update_id?: number;
}

export interface CreateSnapshotInput {
  label?: string;
  kind?: "manual" | "transition" | "auto";
}
