import { FileText, Plus } from 'lucide-react';

interface Props {
  workspaceId: number;
}

/**
 * Placeholder document tree shown inside an expanded workspace row.
 *
 * Plan 1 (this branch): no real documents exist yet. Render a static empty
 * state + a disabled "+ Dokumen Baru" row with a Plan 2 tooltip.
 *
 * Plan 2 will swap the contents with a real document tree from the backend
 * — the consumer (Sp3Sidebar) keeps the same props shape so no callers need
 * to change.
 */
export function WorkspaceDocTree({ workspaceId: _workspaceId }: Props) {
  return (
    <div className="text-xs text-muted-foreground">
      <div className="flex items-center gap-2 px-3 py-1 italic">
        <FileText className="w-3.5 h-3.5 shrink-0" />
        <span>Belum ada dokumen</span>
      </div>
      <div
        className="flex items-center gap-2 px-3 py-1 opacity-50 cursor-not-allowed"
        title="Tersedia di Plan 2"
      >
        <Plus className="w-3.5 h-3.5 shrink-0" />
        <span>+ Dokumen Baru</span>
      </div>
    </div>
  );
}
