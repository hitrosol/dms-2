export type DocumentType = 'kebijakan' | 'sop' | 'juknis';
export type DocumentStatus = 'draft' | 'in_review' | 'pending_approval' | 'approved' | 'archived';

export interface Document {
  id: number;
  workspace_id: number;
  title: string;
  type: DocumentType;
  document_number?: string | null;
  status: DocumentStatus;
  is_favorite?: boolean;     // per-current-user; populated by the workspace doc list
  working_content: unknown;  // TipTap JSON
  created_at: string;
  created_by?: number | null;
  updated_at: string;
  updated_by?: number | null;
}

export interface CreateDocumentInput {
  title: string;
  type: DocumentType;
}

// ─────────────────────────────────────────────────────────────────────────
// Collab refactor additions — load + snapshot + published shapes.
// ─────────────────────────────────────────────────────────────────────────

export interface DocumentLoad {
  document: Document;
  /** Base64-encoded Yjs state binary; pass to Y.applyUpdate after base64 decode. */
  yjs_state: string;
}

export interface SnapshotContributor {
  user_id: number;
  username: string;
}

export interface SnapshotSummary {
  id: number;
  taken_by: number;
  taken_by_username: string;
  taken_at: string;
  kind: "manual" | "transition" | "auto";
  label?: string;
  transition_note?: string;
  workflow_status: string;
  contributors: SnapshotContributor[];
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
