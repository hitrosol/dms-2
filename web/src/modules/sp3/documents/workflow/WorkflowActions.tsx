import { useState } from 'react';
import { Button } from '@/ui/button';
import { useWorkflowTransitions } from './useWorkflowTransitions';
import { TransitionDialog } from './TransitionDialog';
import type { DocumentStatus, WorkflowTransition } from './types';

interface Props {
  docID: number;
  currentStatus: DocumentStatus;
}

export function WorkflowActions({ docID, currentStatus }: Props) {
  const { data, isLoading } = useWorkflowTransitions(docID);
  const [openFor, setOpenFor] = useState<WorkflowTransition | null>(null);

  if (isLoading) return <div className="text-xs text-muted-foreground">Memuat aksi…</div>;
  if (!data || data.available.length === 0) return null;

  const primary = data.available.find(
    (t) => t.to === 'in_review' || t.to === 'pending_approval' || t.to === 'approved',
  );
  const others = data.available.filter((t) => t !== primary);

  return (
    <div className="flex items-center gap-1">
      {others.map((t) => (
        <Button
          key={t.to}
          variant="outline"
          size="sm"
          onClick={() => setOpenFor(t)}
        >
          {t.label}
        </Button>
      ))}
      {primary && (
        <Button
          variant="default"
          size="sm"
          onClick={() => setOpenFor(primary)}
        >
          {primary.label}
        </Button>
      )}
      {openFor && (
        <TransitionDialog
          docID={docID}
          currentStatus={currentStatus}
          transition={openFor}
          open={!!openFor}
          onClose={() => setOpenFor(null)}
        />
      )}
    </div>
  );
}
