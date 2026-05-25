import { useQuery } from '@tanstack/react-query';
import { Skeleton } from '@/ui/skeleton';
import { getPrevApprovedSnapshot, getSnapshotDiff } from '@/api/sp3-document';
import { cn } from '@/lib/utils';
import { diffBlockLines, extractBlockLines } from './snapshotDiff';

interface Props {
  docId: number;
  snapshotId: number;
}

const dateTimeFmt = new Intl.DateTimeFormat('id-ID', {
  day: '2-digit', month: 'short', year: 'numeric',
  hour: '2-digit', minute: '2-digit',
});

export function SnapshotApprovedDiff({ docId, snapshotId }: Props) {
  // Current snapshot's materialized content — reuses the diff endpoint which
  // already returns content_json without yjs_state (lighter than getSnapshot).
  const cur = useQuery({
    queryKey: ['sp3-snapshot-diff', docId, snapshotId],
    queryFn: () => getSnapshotDiff(docId, snapshotId),
  });
  const prev = useQuery({
    queryKey: ['sp3-prev-approved', docId, snapshotId],
    queryFn: () => getPrevApprovedSnapshot(docId, snapshotId),
  });

  if (cur.isLoading || prev.isLoading) {
    return (
      <div className="space-y-2">
        <Skeleton className="h-4 w-1/3" />
        <Skeleton className="h-4 w-full" />
        <Skeleton className="h-4 w-5/6" />
      </div>
    );
  }
  if (cur.isError || prev.isError) {
    return <div className="text-sm text-destructive">Gagal memuat perubahan.</div>;
  }
  if (!prev.data) {
    return (
      <div className="text-sm text-muted-foreground italic">
        Belum ada versi disetujui sebelumnya untuk dibandingkan — ini adalah persetujuan pertama.
      </div>
    );
  }

  const prevLines = extractBlockLines(prev.data.content_json);
  const nextLines = extractBlockLines(cur.data?.content_json);
  const segments = diffBlockLines(prevLines, nextLines);
  const noChange = segments.every((s) => !s.added && !s.removed);

  return (
    <div className="space-y-3">
      <div className="text-xs text-muted-foreground">
        Dibandingkan dengan versi disetujui sebelumnya pada{' '}
        <strong className="text-foreground">{dateTimeFmt.format(new Date(prev.data.taken_at))}</strong>
      </div>
      {noChange ? (
        <div className="text-sm text-muted-foreground italic">
          Tidak ada perubahan konten antara dua versi disetujui ini.
        </div>
      ) : (
        <div className="rounded-md border bg-muted/30 divide-y divide-border/60 text-sm font-mono leading-relaxed overflow-hidden">
          {segments.flatMap((seg, segIdx) =>
            seg.value.map((line, i) => (
              <div
                key={`${segIdx}-${i}`}
                className={cn(
                  'flex items-start gap-2 px-3 py-1.5',
                  seg.added && 'bg-emerald-50 text-emerald-900',
                  seg.removed && 'bg-rose-50 text-rose-900 line-through decoration-rose-300/70',
                  !seg.added && !seg.removed && 'text-muted-foreground',
                )}
              >
                <span aria-hidden className="select-none w-3 shrink-0 text-center text-xs font-bold opacity-70">
                  {seg.added ? '+' : seg.removed ? '−' : ' '}
                </span>
                <span className="whitespace-pre-wrap break-words flex-1">{line || ' '}</span>
              </div>
            )),
          )}
        </div>
      )}
    </div>
  );
}
