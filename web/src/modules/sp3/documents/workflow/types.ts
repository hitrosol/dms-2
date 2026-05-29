export type DocumentStatus = 'draft' | 'in_review' | 'pending_approval' | 'approved' | 'archived';

export interface WorkflowTransition {
  from: DocumentStatus;
  to: DocumentStatus;
  label: string;
}

export interface AvailableTransitions {
  current_status: DocumentStatus;
  available: WorkflowTransition[];
}

export interface TransitionResult {
  document: {
    id: number;
    status: DocumentStatus;
    title: string;
    [key: string]: unknown;
  };
  snapshot: {
    id: number;
    workflow_status: DocumentStatus;
    transition_note?: string | null;
    [key: string]: unknown;
  };
}

export const STATUS_LABELS: Record<DocumentStatus, string> = {
  draft: 'Draft',
  in_review: 'Review',
  pending_approval: 'Persetujuan',
  approved: 'Disetujui',
  archived: 'Diarsipkan',
};
