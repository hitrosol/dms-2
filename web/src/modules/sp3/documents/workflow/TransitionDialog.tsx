import { useState } from 'react';
import { toast } from 'sonner';
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/ui/dialog';
import { Button } from '@/ui/button';
import { Textarea } from '@/ui/textarea';
import { useTransitionMutation } from './useWorkflowTransitions';
import { STATUS_LABELS, type DocumentStatus, type WorkflowTransition } from './types';

interface Props {
  docID: number;
  currentStatus: DocumentStatus;
  transition: WorkflowTransition;
  open: boolean;
  onClose: () => void;
}

function transitionWarning(from: DocumentStatus, to: DocumentStatus): string | null {
  if (from === 'approved' && to === 'draft') {
    return 'Memulai siklus revisi baru. Versi yang dipublish saat ini akan tetap terlihat user biasa sampai revisi disetujui.';
  }
  if (from === 'approved' && to === 'archived') {
    return 'Setelah diarsipkan, dokumen tidak terlihat user biasa. Dapat dibuka kembali oleh admin.';
  }
  if (from === 'archived' && to === 'draft') {
    return 'Membuka dokumen yang diarsipkan untuk diedit kembali.';
  }
  return null;
}

export function TransitionDialog({ docID, currentStatus, transition, open, onClose }: Props) {
  const [note, setNote] = useState('');
  const mut = useTransitionMutation(docID);
  const warning = transitionWarning(currentStatus, transition.to);

  function handleConfirm() {
    mut.mutate(
      { to: transition.to, note },
      {
        onSuccess: () => {
          toast.success(`Status diubah ke "${STATUS_LABELS[transition.to]}"`);
          setNote('');
          onClose();
        },
        onError: (err: Error) => {
          toast.error(err.message);
        },
      },
    );
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) onClose();
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{transition.label}</DialogTitle>
        </DialogHeader>
        <div className="space-y-3">
          <div className="text-sm">
            Status: <strong>{STATUS_LABELS[currentStatus]}</strong> →{' '}
            <strong>{STATUS_LABELS[transition.to]}</strong>
          </div>
          {warning && (
            <div className="text-xs text-amber-900 bg-amber-50 border border-amber-200 rounded p-2">
              {warning}
            </div>
          )}
          <div className="space-y-1">
            <label className="text-xs font-medium text-muted-foreground">
              Catatan (opsional)
            </label>
            <Textarea
              value={note}
              onChange={(e) => setNote(e.target.value)}
              placeholder="Mis: mohon review section payroll"
              rows={3}
              maxLength={2000}
            />
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={mut.isPending}>
            Batal
          </Button>
          <Button onClick={handleConfirm} disabled={mut.isPending}>
            {mut.isPending ? 'Memproses…' : transition.label}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
