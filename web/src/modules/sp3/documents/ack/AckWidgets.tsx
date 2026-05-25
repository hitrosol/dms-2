import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { CheckCircle2, Check } from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@/ui/button';
import { ackDocument, fetchAckStatus, unackDocument } from '@/api/sp3-ack';
import { ApiError } from '@/api/types';
import { AckPanel } from './AckPanel';

interface Props {
  docId: number;
  /** When true, owner/admin tabs (Pending, Per-versi) are shown in the panel. */
  showOwnerView: boolean;
}

/**
 * AckChip — compact "N/M sudah baca" header indicator. Clickable to open the
 * full panel. Hidden when the document has no approved version yet.
 */
export function AckChip({ docId, showOwnerView }: Props) {
  const [panelOpen, setPanelOpen] = useState(false);
  const { data } = useQuery({
    queryKey: ['sp3-ack', docId],
    queryFn: () => fetchAckStatus(docId),
    enabled: !Number.isNaN(docId) && docId > 0,
  });

  if (!data || data.latest_snapshot_id == null) return null;
  const acked = data.my_ack != null;
  return (
    <>
      <button
        type="button"
        onClick={() => setPanelOpen(true)}
        className={
          'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs transition-colors ' +
          (acked
            ? 'border-emerald-300 bg-emerald-50 text-emerald-700 hover:bg-emerald-100'
            : 'border-border bg-muted text-muted-foreground hover:bg-accent')
        }
        title="Lihat detail acknowledgement"
      >
        {acked && <Check className="h-3 w-3" />}
        <span className="font-mono">
          {data.ack_count}/{data.total_eligible}
        </span>
        <span>sudah baca</span>
      </button>
      <AckPanel
        open={panelOpen}
        onOpenChange={setPanelOpen}
        status={data}
        showOwnerView={showOwnerView}
      />
    </>
  );
}

/**
 * AckButton — prominent "Saya sudah baca" CTA at the bottom of the doc.
 * When already acked, switches to a disabled "Sudah ditandai" state with
 * timestamp + an "Batalkan" option for accidental clicks.
 */
export function AckButton({ docId, showOwnerView }: Props) {
  const qc = useQueryClient();
  const { data, isLoading } = useQuery({
    queryKey: ['sp3-ack', docId],
    queryFn: () => fetchAckStatus(docId),
    enabled: !Number.isNaN(docId) && docId > 0,
  });

  const ack = useMutation({
    mutationFn: () => ackDocument(docId),
    onSuccess: (s) => {
      qc.setQueryData(['sp3-ack', docId], s);
      toast.success('Tersimpan: sudah dibaca');
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menandai sudah baca';
      toast.error(msg);
    },
  });
  const unack = useMutation({
    mutationFn: () => unackDocument(docId),
    onSuccess: (s) => {
      qc.setQueryData(['sp3-ack', docId], s);
      toast.success('Tanda sudah baca dibatalkan');
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal membatalkan';
      toast.error(msg);
    },
  });

  if (isLoading || !data || data.latest_snapshot_id == null) return null;
  const acked = data.my_ack != null;
  const ackedAt = data.my_ack ? new Date(data.my_ack) : null;

  return (
    <div className="mt-8 border-t pt-6">
      {acked ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-emerald-200 bg-emerald-50 px-4 py-3">
          <div className="inline-flex items-center gap-2 text-sm text-emerald-900">
            <CheckCircle2 className="h-5 w-5 text-emerald-600" />
            <span>
              Anda sudah menandai dokumen ini{ackedAt && (
                <>
                  {' '}pada{' '}
                  <strong>
                    {new Intl.DateTimeFormat('id-ID', {
                      day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit',
                    }).format(ackedAt)}
                  </strong>
                </>
              )}.
            </span>
          </div>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => unack.mutate()}
            disabled={unack.isPending}
          >
            Batalkan
          </Button>
        </div>
      ) : (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="text-sm text-muted-foreground">
            Sudah membaca dokumen ini? Tandai supaya owner tahu.
          </div>
          <Button
            onClick={() => ack.mutate()}
            disabled={ack.isPending}
            className="bg-emerald-600 hover:bg-emerald-700 text-white"
          >
            <CheckCircle2 className="h-4 w-4 mr-1.5" />
            Saya sudah baca
          </Button>
        </div>
      )}
      {/* Use showOwnerView arg so its signature mirrors AckChip — keeps the
          two widget exports interchangeable from a caller's perspective. */}
      <span className="hidden" data-owner-view={showOwnerView ? '1' : '0'} />
    </div>
  );
}
