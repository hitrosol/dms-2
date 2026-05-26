import { X } from 'lucide-react';
import { Button } from '@/ui/button';
import { Skeleton } from '@/ui/skeleton';
import { useAuditQuery } from './useAuditQuery';
import { AuditEntryRow } from './AuditEntryRow';

interface Props {
  docId: number;
  onClose: () => void;
}

export function DocAuditPanel({ docId, onClose }: Props) {
  const q = useAuditQuery({ document_id: docId, limit: 50 });

  return (
    <aside className="w-[360px] shrink-0 border-l bg-card flex flex-col h-full">
      <header className="px-4 py-3 border-b flex items-center justify-between">
        <h2 className="text-sm font-semibold">Riwayat</h2>
        <Button variant="ghost" size="icon" onClick={onClose} aria-label="Tutup">
          <X className="h-4 w-4" />
        </Button>
      </header>
      <div className="flex-1 overflow-y-auto px-3 py-2">
        {q.isLoading && (
          <div className="space-y-2 p-2">
            {Array.from({ length: 6 }).map((_, i) => <Skeleton key={i} className="h-10" />)}
          </div>
        )}
        {q.isError && (
          <div className="p-4 text-sm text-destructive">Gagal memuat riwayat</div>
        )}
        {!q.isLoading && q.entries.length === 0 && (
          <div className="p-6 text-center text-sm text-muted-foreground">
            Belum ada aktivitas tercatat.
          </div>
        )}
        {q.entries.map((e) => <AuditEntryRow key={e.id} entry={e} />)}
        {q.hasMore && (
          <div className="p-3 text-center">
            <Button variant="outline" size="sm" onClick={() => q.loadMore()} disabled={q.isFetchingMore}>
              {q.isFetchingMore ? 'Memuat…' : 'Muat lebih banyak'}
            </Button>
          </div>
        )}
      </div>
    </aside>
  );
}
