import { useEffect, useState } from 'react';
import { Button } from '@/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogFooter } from '@/ui/dialog';
import { Input } from '@/ui/input';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from '@/ui/sheet';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { createSnapshot, listSnapshots, restoreSnapshot } from '@/api/sp3-document';
import { History, Save } from 'lucide-react';
import { cn } from '@/lib/utils';
import { SnapshotPreview } from './SnapshotPreview';

interface Props {
  docId: number;
  canWrite: boolean;
}

const KIND_LABEL: Record<string, string> = {
  manual: 'Manual',
  transition: 'Transisi',
  auto: 'Otomatis',
};

export function SnapshotMenu({ docId, canWrite }: Props) {
  const qc = useQueryClient();
  const [saveOpen, setSaveOpen] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [label, setLabel] = useState('');
  const [selectedId, setSelectedId] = useState<number | null>(null);

  const list = useQuery({
    queryKey: ['sp3-snapshots', docId],
    queryFn: () => listSnapshots(docId),
    enabled: historyOpen,
  });

  // Auto-select the most recent snapshot when the sheet opens or list arrives.
  useEffect(() => {
    if (!historyOpen) {
      setSelectedId(null);
      return;
    }
    if (selectedId == null && list.data && list.data.length > 0) {
      setSelectedId(list.data[0].id);
    }
  }, [historyOpen, list.data, selectedId]);

  const save = useMutation({
    mutationFn: () => createSnapshot(docId, { label: label || undefined, kind: 'manual' }),
    onSuccess: () => {
      setSaveOpen(false);
      setLabel('');
      qc.invalidateQueries({ queryKey: ['sp3-snapshots', docId] });
    },
  });

  const restore = useMutation({
    mutationFn: (sid: number) => restoreSnapshot(docId, sid),
    onSuccess: (marker) => {
      setHistoryOpen(false);
      qc.invalidateQueries({ queryKey: ['sp3-snapshots', docId] });
      // The marker snapshot returned by backend contains the target's content_json.
      // Dispatch to the active editor so it rewrites via setContent — that triggers
      // a y-prosemirror update which lands in the Yjs op log as a normal user edit
      // (append-only audit preserved) and auto-syncs to all connected peers.
      window.dispatchEvent(new CustomEvent('collab:restore', {
        detail: { docId, contentJson: marker.content_json },
      }));
    },
  });

  const selected = list.data?.find((s) => s.id === selectedId) ?? null;

  return (
    <>
      {canWrite && (
        <Button variant="ghost" size="sm" onClick={() => setSaveOpen(true)}>
          <Save className="h-4 w-4 mr-1" /> Simpan Versi
        </Button>
      )}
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
              Pilih versi di kanan untuk pratinjau di kiri. Klik Restore untuk mengembalikan dokumen ke versi tersebut.
            </SheetDescription>
          </SheetHeader>

          <div className="flex-1 flex min-h-0">
            {/* LEFT — preview content (Notion-style) */}
            <div className="flex-1 overflow-auto px-6 py-5">
              {list.isLoading && (
                <div className="text-sm text-muted-foreground">Memuat daftar versi…</div>
              )}
              {!list.isLoading && (!list.data || list.data.length === 0) && (
                <div className="text-sm text-muted-foreground text-center py-12">
                  Belum ada snapshot. Klik "Simpan Versi" untuk membuat snapshot pertama.
                </div>
              )}
              {selected && (
                <div className="space-y-4">
                  <div>
                    <h2 className="text-lg font-semibold">
                      {selected.label ?? `Snapshot #${selected.id}`}
                    </h2>
                    <div className="text-xs text-muted-foreground mt-1">
                      {new Date(selected.taken_at).toLocaleString()} • {KIND_LABEL[selected.kind] ?? selected.kind}
                    </div>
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
                    <div className="text-sm font-medium truncate">
                      {s.label ?? `Snapshot #${s.id}`}
                    </div>
                    <div className="text-xs text-muted-foreground mt-0.5">
                      {new Date(s.taken_at).toLocaleString()}
                    </div>
                    <div className="text-[10px] uppercase tracking-wide text-muted-foreground mt-0.5">
                      {KIND_LABEL[s.kind] ?? s.kind}
                    </div>
                  </button>
                ))}
              </div>
            </aside>
          </div>

          {/* FOOTER — action for selected */}
          {selected && canWrite && (
            <div className="border-t px-6 py-3 flex justify-end gap-2">
              <Button
                variant="default"
                onClick={() => restore.mutate(selected.id)}
                disabled={restore.isPending}
              >
                {restore.isPending ? 'Memulihkan…' : 'Restore versi ini'}
              </Button>
            </div>
          )}
        </SheetContent>
      </Sheet>

      <Dialog open={saveOpen} onOpenChange={setSaveOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Simpan Versi</DialogTitle>
            <DialogDescription>Beri label untuk versi ini (opsional).</DialogDescription>
          </DialogHeader>
          <Input
            placeholder="Label versi (opsional)"
            value={label}
            onChange={(e) => setLabel(e.target.value)}
          />
          <DialogFooter>
            <Button variant="ghost" onClick={() => setSaveOpen(false)}>
              Batal
            </Button>
            <Button onClick={() => save.mutate()} disabled={save.isPending}>
              {save.isPending ? 'Menyimpan…' : 'Simpan'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
