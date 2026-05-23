import { useState } from 'react';
import { Button } from '@/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from '@/ui/dialog';
import { Input } from '@/ui/input';
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from '@/ui/sheet';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { createSnapshot, listSnapshots, restoreSnapshot } from '@/api/sp3-document';
import { History, Save } from 'lucide-react';

interface Props {
  docId: number;
  canWrite: boolean;
}

export function SnapshotMenu({ docId, canWrite }: Props) {
  const qc = useQueryClient();
  const [saveOpen, setSaveOpen] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [label, setLabel] = useState('');

  const list = useQuery({
    queryKey: ['sp3-snapshots', docId],
    queryFn: () => listSnapshots(docId),
    enabled: historyOpen,
  });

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
    onSuccess: () => {
      setHistoryOpen(false);
      qc.invalidateQueries({ queryKey: ['sp3-snapshots', docId] });
      // Frontend listener forces a useCollabDoc reset via parent's key change.
      window.dispatchEvent(new CustomEvent('collab:reload', { detail: { docId } }));
    },
  });

  return (
    <>
      {canWrite && (
        <Button variant="ghost" size="sm" onClick={() => setSaveOpen(true)}>
          <Save className="h-4 w-4 mr-1" /> Simpan Versi
        </Button>
      )}
      <Sheet open={historyOpen} onOpenChange={setHistoryOpen}>
        <SheetTrigger asChild>
          <Button variant="ghost" size="sm">
            <History className="h-4 w-4 mr-1" /> Riwayat
          </Button>
        </SheetTrigger>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>Riwayat Versi</SheetTitle>
          </SheetHeader>
          <div className="mt-4 space-y-2">
            {list.data?.map((s) => (
              <div key={s.id} className="flex items-center justify-between p-2 rounded border">
                <div>
                  <div className="text-sm font-medium">{s.label ?? `Snapshot #${s.id}`}</div>
                  <div className="text-xs text-muted-foreground">
                    {new Date(s.taken_at).toLocaleString()} • {s.kind}
                  </div>
                </div>
                {canWrite && (
                  <Button variant="outline" size="sm" onClick={() => restore.mutate(s.id)}>
                    Restore
                  </Button>
                )}
              </div>
            ))}
            {list.data?.length === 0 && (
              <div className="text-sm text-muted-foreground text-center py-8">Belum ada snapshot</div>
            )}
          </div>
        </SheetContent>
      </Sheet>

      <Dialog open={saveOpen} onOpenChange={setSaveOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Simpan Versi</DialogTitle>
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
