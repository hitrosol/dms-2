import { useEffect, useMemo, useState } from 'react';
import { Button } from '@/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/ui/dialog';
import { Input } from '@/ui/input';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from '@/ui/sheet';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { listSnapshots, renameSnapshot, restoreSnapshot } from '@/api/sp3-document';
import { History, Pencil, X } from 'lucide-react';
import { cn } from '@/lib/utils';
import { SnapshotPreview } from './SnapshotPreview';
import type { SnapshotSummary } from '../types';

interface Props {
  docId: number;
  canWrite: boolean;
}

const dateTimeFmt = new Intl.DateTimeFormat('id-ID', {
  day: '2-digit', month: 'short', year: 'numeric',
  hour: '2-digit', minute: '2-digit', second: '2-digit',
});

function formatTimestamp(iso: string): string {
  return dateTimeFmt.format(new Date(iso));
}

export function SnapshotMenu({ docId, canWrite }: Props) {
  const qc = useQueryClient();
  const [historyOpen, setHistoryOpen] = useState(false);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [renameTarget, setRenameTarget] = useState<SnapshotSummary | null>(null);
  const [renameInput, setRenameInput] = useState('');

  const list = useQuery({
    queryKey: ['sp3-snapshots', docId],
    queryFn: () => listSnapshots(docId),
    enabled: historyOpen,
  });

  useEffect(() => {
    if (!historyOpen) {
      setSelectedId(null);
      return;
    }
    if (selectedId == null && list.data && list.data.length > 0) {
      setSelectedId(list.data[0].id);
    }
  }, [historyOpen, list.data, selectedId]);

  const rename = useMutation({
    mutationFn: ({ snapshotId, label }: { snapshotId: number; label: string | null }) =>
      renameSnapshot(docId, snapshotId, label),
    onSuccess: () => {
      setRenameTarget(null);
      setRenameInput('');
      qc.invalidateQueries({ queryKey: ['sp3-snapshots', docId] });
    },
  });

  const restore = useMutation({
    mutationFn: (sid: number) => restoreSnapshot(docId, sid),
    onSuccess: (marker) => {
      setHistoryOpen(false);
      qc.invalidateQueries({ queryKey: ['sp3-snapshots', docId] });
      window.dispatchEvent(new CustomEvent('collab:restore', {
        detail: { docId, contentJson: marker.content_json },
      }));
    },
  });

  const selected = useMemo(
    () => list.data?.find((s) => s.id === selectedId) ?? null,
    [list.data, selectedId],
  );

  const openRename = (target: SnapshotSummary) => {
    setRenameTarget(target);
    setRenameInput(target.label ?? '');
  };

  return (
    <>
      <Sheet open={historyOpen} onOpenChange={setHistoryOpen}>
        <SheetTrigger asChild>
          <Button variant="ghost" size="icon" title="Riwayat versi" aria-label="Riwayat versi">
            <History className="h-4 w-4" />
          </Button>
        </SheetTrigger>
        <SheetContent className="w-full sm:max-w-4xl p-0 flex flex-col">
          <SheetHeader className="px-6 pt-6 pb-4 border-b">
            <SheetTitle>Riwayat Versi</SheetTitle>
            <SheetDescription>
              Versi otomatis tersimpan setelah 5 menit tanpa perubahan. Klik versi di kanan untuk pratinjau, beri nama agar mudah ditemukan, atau pulihkan dokumen ke versi tersebut.
            </SheetDescription>
          </SheetHeader>

          <div className="flex-1 flex min-h-0">
            {/* LEFT — preview */}
            <div className="flex-1 overflow-auto px-6 py-5">
              {list.isLoading && (
                <div className="text-sm text-muted-foreground">Memuat daftar versi…</div>
              )}
              {!list.isLoading && (!list.data || list.data.length === 0) && (
                <div className="text-sm text-muted-foreground text-center py-12">
                  Belum ada versi. Edit dokumen, lalu tunggu hingga versi otomatis tersimpan.
                </div>
              )}
              {selected && (
                <div className="space-y-4">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      {selected.label ? (
                        <>
                          <h2 className="text-lg font-semibold truncate">{selected.label}</h2>
                          <div className="text-xs text-muted-foreground mt-1">
                            {formatTimestamp(selected.taken_at)}
                          </div>
                        </>
                      ) : (
                        <h2 className="text-lg font-semibold">
                          {formatTimestamp(selected.taken_at)}
                        </h2>
                      )}
                    </div>
                    {canWrite && (
                      <div className="flex items-center gap-1 shrink-0">
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => openRename(selected)}
                          title={selected.label ? 'Edit nama' : 'Beri nama'}
                        >
                          <Pencil className="h-3.5 w-3.5 mr-1" />
                          {selected.label ? 'Edit nama' : 'Beri nama'}
                        </Button>
                        {selected.label && (
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => rename.mutate({ snapshotId: selected.id, label: null })}
                            disabled={rename.isPending}
                            title="Hapus nama versi"
                          >
                            <X className="h-3.5 w-3.5 mr-1" /> Hapus nama
                          </Button>
                        )}
                      </div>
                    )}
                  </div>
                  <div className="border-t pt-4">
                    <SnapshotPreview docId={docId} snapshotId={selected.id} />
                  </div>
                </div>
              )}
            </div>

            {/* RIGHT — list */}
            <aside className="w-72 shrink-0 border-l overflow-auto">
              <div className="p-2 space-y-1">
                {list.data?.map((s) => (
                  <button
                    key={s.id}
                    onClick={() => setSelectedId(s.id)}
                    className={cn(
                      'w-full text-left px-3 py-2 rounded-md transition-colors',
                      'hover:bg-accent',
                      selectedId === s.id && 'bg-accent',
                    )}
                  >
                    {s.label ? (
                      <>
                        <div className="text-sm font-medium truncate">{s.label}</div>
                        <div className="text-xs text-muted-foreground mt-0.5">
                          {formatTimestamp(s.taken_at)}
                        </div>
                      </>
                    ) : (
                      <div className="text-sm font-medium">{formatTimestamp(s.taken_at)}</div>
                    )}
                  </button>
                ))}
              </div>
            </aside>
          </div>

          {selected && canWrite && (
            <div className="border-t px-6 py-3 flex justify-end gap-2">
              <Button
                variant="default"
                onClick={() => restore.mutate(selected.id)}
                disabled={restore.isPending}
              >
                {restore.isPending ? 'Memulihkan…' : 'Pulihkan ke versi ini'}
              </Button>
            </div>
          )}
        </SheetContent>
      </Sheet>

      <Dialog open={renameTarget !== null} onOpenChange={(o) => { if (!o) setRenameTarget(null); }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{renameTarget?.label ? 'Edit nama versi' : 'Beri nama versi'}</DialogTitle>
            <DialogDescription>
              {renameTarget ? formatTimestamp(renameTarget.taken_at) : ''}
            </DialogDescription>
          </DialogHeader>
          <Input
            placeholder="Nama versi"
            value={renameInput}
            onChange={(e) => setRenameInput(e.target.value)}
            autoFocus
            onKeyDown={(e) => {
              if (e.key === 'Enter' && renameTarget && renameInput.trim()) {
                rename.mutate({ snapshotId: renameTarget.id, label: renameInput.trim() });
              }
            }}
          />
          <DialogFooter>
            <Button variant="ghost" onClick={() => setRenameTarget(null)}>
              Batal
            </Button>
            <Button
              onClick={() => {
                if (!renameTarget) return;
                const v = renameInput.trim();
                rename.mutate({ snapshotId: renameTarget.id, label: v ? v : null });
              }}
              disabled={rename.isPending || !renameInput.trim()}
            >
              {rename.isPending ? 'Menyimpan…' : 'Simpan'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
