import { useState } from 'react';
import { Button } from '@/ui/button';
import { DropdownMenuItem } from '@/ui/dropdown-menu';
import { useWorkflowTransitions } from './useWorkflowTransitions';
import { TransitionDialog } from './TransitionDialog';
import type { DocumentStatus, WorkflowTransition } from './types';

interface Props {
  docID: number;
  currentStatus: DocumentStatus;
}

// The primary header button is the single *forward* progression edge for the
// current state. Classifying by target state alone is wrong: `in_review` is a
// forward target from `draft` but ALSO the backward target of the
// `pending_approval → in_review` ("Kembalikan ke Review") return edge — which
// would otherwise hijack the primary slot and hide "Setujui Final". Match the
// exact forward (from → to) edge instead. Return/revise/archive edges fall
// through to the secondary kebab.
const FORWARD_EDGES = new Set([
  'draft|in_review',
  'in_review|pending_approval',
  'pending_approval|approved',
]);

function isPrimary(t: WorkflowTransition) {
  return FORWARD_EDGES.has(`${t.from}|${t.to}`);
}

/**
 * WorkflowActions renders only the *primary* transition (Submit/Approve/Publish)
 * as a header button. Non-primary transitions like "Revisi (Siklus baru)" live
 * in the page-level kebab via {@link WorkflowSecondaryMenuItems}.
 */
export function WorkflowActions({ docID, currentStatus }: Props) {
  const { data, isLoading } = useWorkflowTransitions(docID);
  const [openFor, setOpenFor] = useState<WorkflowTransition | null>(null);

  if (isLoading) return <div className="text-xs text-muted-foreground">Memuat aksi…</div>;
  if (!data) return null;

  const primary = data.available.find(isPrimary);
  if (!primary) return null;

  return (
    <div className="flex items-center gap-1">
      <Button
        variant="default"
        size="sm"
        onClick={() => setOpenFor(primary)}
      >
        {primary.label}
      </Button>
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

interface SecondaryProps {
  docID: number;
  currentStatus: DocumentStatus;
}

/**
 * WorkflowSecondaryMenuItems returns one DropdownMenuItem per non-primary
 * workflow transition. Designed to be embedded in the page-level kebab menu
 * alongside other items (e.g., Arsipkan).
 */
export function WorkflowSecondaryMenuItems({ docID, currentStatus }: SecondaryProps) {
  const { data } = useWorkflowTransitions(docID);
  const [openFor, setOpenFor] = useState<WorkflowTransition | null>(null);

  if (!data) return null;
  // Exclude the approved→archived ("Arsipkan") transition: the page-level kebab
  // already exposes an icon'd destructive "Arsipkan" (soft-delete), and showing
  // both produced a confusing duplicate label.
  const secondary = data.available.filter((t) => !isPrimary(t) && t.to !== 'archived');
  if (secondary.length === 0) return null;

  return (
    <>
      {secondary.map((t) => (
        <DropdownMenuItem
          key={t.to}
          onSelect={(e) => {
            e.preventDefault();
            setOpenFor(t);
          }}
        >
          {t.label}
        </DropdownMenuItem>
      ))}
      {openFor && (
        <TransitionDialog
          docID={docID}
          currentStatus={currentStatus}
          transition={openFor}
          open={!!openFor}
          onClose={() => setOpenFor(null)}
        />
      )}
    </>
  );
}
