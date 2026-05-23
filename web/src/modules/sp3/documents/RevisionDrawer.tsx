import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Pin, RefreshCw, type LucideIcon } from 'lucide-react';
import { fetchRevisions, fetchRevision } from '@/api/sp3-document';
import {
  Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle,
} from '@/ui/sheet';
import { Skeleton } from '@/ui/skeleton';
import { cn } from '@/lib/utils';
import { EditorChrome } from './editor/EditorChrome';

interface Props {
  documentId: number;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

const SAVE_ICON: Record<string, LucideIcon> = {
  manual: Pin,
  autosave: RefreshCw,
  transition: RefreshCw,
};

const SAVE_LABEL: Record<string, string> = {
  manual: 'Manual',
  autosave: 'Autosave',
  transition: 'Transition',
};

function formatTs(iso: string): string {
  const d = new Date(iso);
  return d.toLocaleString('id-ID', {
    day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit', second: '2-digit',
  });
}

export function RevisionDrawer({ documentId, open, onOpenChange }: Props) {
  const [selected, setSelected] = useState<number | null>(null);

  const listQuery = useQuery({
    queryKey: ['sp3-revisions', documentId],
    queryFn: () => fetchRevisions(documentId, 100),
    enabled: open && !Number.isNaN(documentId),
  });

  const revisionQuery = useQuery({
    queryKey: ['sp3-revision', documentId, selected],
    queryFn: () => fetchRevision(documentId, selected!),
    enabled: open && selected != null,
  });

  return (
    <Sheet open={open} onOpenChange={(o) => { onOpenChange(o); if (!o) setSelected(null); }}>
      <SheetContent side="right" className="w-[480px] sm:max-w-[480px] overflow-y-auto">
        <SheetHeader>
          <SheetTitle>Riwayat Revisi</SheetTitle>
          <SheetDescription>Preview saja — restore tersedia di Plan 3.</SheetDescription>
        </SheetHeader>

        {listQuery.isLoading && (
          <div className="space-y-2 mt-4">
            {Array.from({ length: 5 }).map((_, i) => <Skeleton key={i} className="h-12 w-full" />)}
          </div>
        )}

        {listQuery.data && (
          <div className="mt-4 space-y-1">
            {listQuery.data.length === 0 ? (
              <p className="text-xs text-muted-foreground italic">Belum ada revisi.</p>
            ) : (
              listQuery.data.map((rv) => {
                const Icon = SAVE_ICON[rv.save_type] ?? RefreshCw;
                const isSelected = selected === rv.id;
                return (
                  <button
                    key={rv.id}
                    onClick={() => setSelected(rv.id)}
                    className={cn(
                      'w-full flex items-start gap-2 px-3 py-2 rounded-md text-left transition-colors',
                      isSelected ? 'bg-accent text-accent-foreground' : 'hover:bg-muted',
                    )}
                  >
                    <Icon className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                    <div className="flex-1 min-w-0">
                      <div className="text-sm">{formatTs(rv.saved_at)}</div>
                      <div className="text-xs text-muted-foreground">
                        {SAVE_LABEL[rv.save_type] ?? rv.save_type} · #{rv.saved_by}
                      </div>
                    </div>
                  </button>
                );
              })
            )}
          </div>
        )}

        {selected != null && (
          <div className="mt-4 border-t border-border pt-3">
            <h3 className="text-sm font-semibold mb-2">Preview</h3>
            {revisionQuery.isLoading && <Skeleton className="h-40 w-full" />}
            {revisionQuery.data && (
              <EditorChrome
                content={(revisionQuery.data.content ?? {}) as object}
                editable={false}
              />
            )}
          </div>
        )}
      </SheetContent>
    </Sheet>
  );
}
