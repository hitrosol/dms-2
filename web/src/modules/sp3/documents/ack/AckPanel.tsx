import { useMemo, useState } from 'react';
import { CheckCircle2, Clock, History } from 'lucide-react';
import {
  Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle,
} from '@/ui/sheet';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/ui/tabs';
import { cn } from '@/lib/utils';
import type { AckStatus } from '@/api/sp3-ack';

const tsFmt = new Intl.DateTimeFormat('id-ID', {
  day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit',
});

function isZeroTs(s: string): boolean {
  return !s || s.startsWith('0001-01-01');
}

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  status: AckStatus;
  /** When true the Pending and per-version tabs are shown. Biasa users get
   *  only the simple Acknowledged list. */
  showOwnerView: boolean;
}

export function AckPanel({ open, onOpenChange, status, showOwnerView }: Props) {
  const [tab, setTab] = useState<'acked' | 'pending' | 'versions'>('acked');

  const sortedAcked = useMemo(
    () => [...status.acknowledged].sort((a, b) => a.ack_at.localeCompare(b.ack_at)),
    [status.acknowledged],
  );

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="sm:max-w-md p-0 flex flex-col">
        <SheetHeader className="px-6 py-4 border-b">
          <SheetTitle>Acknowledgement</SheetTitle>
          <SheetDescription>
            {status.ack_count} dari {status.total_eligible} anggota workspace sudah membaca versi terbaru.
          </SheetDescription>
        </SheetHeader>
        <div className="flex-1 overflow-y-auto px-6 py-4">
          {showOwnerView ? (
            <Tabs value={tab} onValueChange={(v) => setTab(v as typeof tab)}>
              <TabsList className="mb-3">
                <TabsTrigger value="acked">
                  Sudah ({status.ack_count})
                </TabsTrigger>
                <TabsTrigger value="pending">
                  Belum ({status.pending.length})
                </TabsTrigger>
                <TabsTrigger value="versions">
                  Per-versi
                </TabsTrigger>
              </TabsList>

              <TabsContent value="acked" className="space-y-1.5">
                {sortedAcked.length === 0 ? (
                  <div className="text-sm italic text-muted-foreground py-6 text-center">
                    Belum ada yang menandai sudah baca.
                  </div>
                ) : (
                  sortedAcked.map((e) => (
                    <div key={e.user_id} className="flex items-center justify-between gap-3 py-1.5 text-sm">
                      <span className="inline-flex items-center gap-2 truncate">
                        <CheckCircle2 className="h-4 w-4 text-emerald-600 shrink-0" />
                        <span className="truncate">{e.username}</span>
                      </span>
                      <span className="text-xs text-muted-foreground shrink-0">
                        {tsFmt.format(new Date(e.ack_at))}
                      </span>
                    </div>
                  ))
                )}
              </TabsContent>

              <TabsContent value="pending" className="space-y-1.5">
                {status.pending.length === 0 ? (
                  <div className="text-sm italic text-muted-foreground py-6 text-center">
                    Semua anggota sudah membaca.
                  </div>
                ) : (
                  status.pending.map((e) => (
                    <div key={e.user_id} className="flex items-center gap-2 py-1.5 text-sm">
                      <Clock className="h-4 w-4 text-amber-600 shrink-0" />
                      <span className="truncate">{e.username}</span>
                    </div>
                  ))
                )}
              </TabsContent>

              <TabsContent value="versions" className="space-y-2">
                {status.versions.length === 0 ? (
                  <div className="text-sm italic text-muted-foreground py-6 text-center">
                    Dokumen belum pernah di-approve.
                  </div>
                ) : (
                  status.versions.map((v, i) => (
                    <div
                      key={v.snapshot_id}
                      className={cn(
                        'rounded-md border px-3 py-2 text-sm',
                        v.is_latest ? 'border-primary/40 bg-primary/5' : 'border-border',
                      )}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="inline-flex items-center gap-2 font-medium">
                          <History className="h-4 w-4 text-muted-foreground shrink-0" />
                          v{status.versions.length - i}
                          {v.is_latest && (
                            <span className="text-xs font-normal text-primary">(terbaru)</span>
                          )}
                        </span>
                        <span className="font-mono text-xs text-muted-foreground">
                          {v.ack_count} ack
                        </span>
                      </div>
                      <div className="mt-1 text-xs text-muted-foreground">
                        {tsFmt.format(new Date(v.approved_at))}
                        {v.approved_by_username && (
                          <> · oleh <strong className="text-foreground">{v.approved_by_username}</strong></>
                        )}
                      </div>
                    </div>
                  ))
                )}
              </TabsContent>
            </Tabs>
          ) : (
            // Biasa user: just the acknowledged list, no Pending / Versions.
            <div className="space-y-1.5">
              {sortedAcked.length === 0 ? (
                <div className="text-sm italic text-muted-foreground py-6 text-center">
                  Belum ada yang menandai sudah baca.
                </div>
              ) : (
                sortedAcked.map((e) => (
                  <div key={e.user_id} className="flex items-center justify-between gap-3 py-1.5 text-sm">
                    <span className="inline-flex items-center gap-2 truncate">
                      <CheckCircle2 className="h-4 w-4 text-emerald-600 shrink-0" />
                      <span className="truncate">{e.username}</span>
                    </span>
                    <span className="text-xs text-muted-foreground shrink-0">
                      {!isZeroTs(e.ack_at) && tsFmt.format(new Date(e.ack_at))}
                    </span>
                  </div>
                ))
              )}
            </div>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
