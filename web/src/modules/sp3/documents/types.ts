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
