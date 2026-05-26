import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { FileText, Plus } from 'lucide-react';
import { fetchDocumentsInWorkspace } from '@/api/sp3-document';
import { Card } from '@/ui/card';
import { Badge } from '@/ui/badge';
import { Button } from '@/ui/button';
import { Skeleton } from '@/ui/skeleton';
import { EmptyState } from '@/components/EmptyState';
import { CreateDocumentDialog } from './CreateDocumentDialog';
import { WorkflowStatusBadge } from './workflow/WorkflowStatusBadge';
import type { DocumentStatus } from './workflow/types';
import { useImportListQuery } from '../import/useImportListQuery';

interface Props {
  workspaceId: number;
  canCreate: boolean;
}

const TYPE_LABEL: Record<string, string> = {
  kebijakan: 'Kebijakan',
  sop: 'SOP',
  juknis: 'Juknis',
};

function timeAgo(iso: string): string {
  const t = new Date(iso).getTime();
  const diffMin = Math.floor((Date.now() - t) / 60000);
  if (diffMin < 1) return 'baru saja';
  if (diffMin < 60) return `${diffMin} menit lalu`;
  const diffH = Math.floor(diffMin / 60);
  if (diffH < 24) return `${diffH} jam lalu`;
  const diffD = Math.floor(diffH / 24);
  if (diffD < 30) return `${diffD} hari lalu`;
  return new Date(iso).toLocaleDateString('id-ID');
}

export function DocumentList({ workspaceId, canCreate }: Props) {
  const { data, isLoading, error } = useQuery({
    queryKey: ['sp3-documents', workspaceId],
    queryFn: () => fetchDocumentsInWorkspace(workspaceId),
    enabled: !Number.isNaN(workspaceId) && workspaceId > 0,
  });
  const importsQuery = useImportListQuery(workspaceId, {
    refetchInterval: 10000,
  });
  const importByDoc = new Map(
    (importsQuery.data ?? []).map((r) => [r.document_id, r])
  );

  if (isLoading) {
    return (
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
        {Array.from({ length: 3 }).map((_, i) => (
          <Skeleton key={i} className="h-28 w-full" />
        ))}
      </div>
    );
  }

  if (error) {
    return <p className="text-sm text-destructive">Gagal memuat dokumen.</p>;
  }

  const docs = data ?? [];

  if (docs.length === 0) {
    return (
      <Card className="p-0">
        <EmptyState
          icon={FileText}
          title="Belum ada dokumen"
          description={canCreate
            ? 'Buat dokumen pertama untuk mulai mengelola panduan.'
            : 'Belum ada dokumen di workspace ini.'}
          cta={canCreate ? (
            <CreateDocumentDialog
              workspaceId={workspaceId}
              trigger={
                <Button>
                  <Plus className="w-4 h-4 mr-2" /> Dokumen Baru
                </Button>
              }
            />
          ) : undefined}
        />
      </Card>
    );
  }

  return (
    <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
      {docs.map((d) => (
        <Link key={d.id} to={`/sp3/workspaces/${workspaceId}/doc/${d.id}`} className="block">
          <Card className="p-4 h-full hover:border-primary hover:shadow-sm-soft transition-colors">
            <div className="flex items-center gap-2 mb-2">
              <Badge variant="outline" className="text-xs uppercase tracking-wide">
                {TYPE_LABEL[d.type] ?? d.type}
              </Badge>
              {d.document_number ? (
                <span className="text-xs text-muted-foreground font-mono">
                  {d.document_number}
                </span>
              ) : (
                <span className="text-xs italic text-muted-foreground/60">
                  belum bernomor
                </span>
              )}
            </div>
            <div className="flex items-start justify-between gap-2 mb-2">
              <h3 className="font-medium text-foreground line-clamp-2 flex-1">{d.title}</h3>
              <div className="flex flex-col items-end gap-1">
                <WorkflowStatusBadge status={d.status as DocumentStatus} size="sm" />
                {/* import status badge */}
                {(() => {
                  const imp = importByDoc.get(d.id);
                  if (!imp) return null;
                  if (imp.ocr_status === 'processing') {
                    return <span className="text-xs px-2 py-0.5 rounded bg-orange-100 text-orange-700">Memproses</span>;
                  }
                  if (imp.ocr_status === 'pending') {
                    return <span className="text-xs px-2 py-0.5 rounded bg-yellow-100 text-yellow-700">Antrian</span>;
                  }
                  if (imp.ocr_status === 'failed') {
                    return (
                      <span
                        className="text-xs px-2 py-0.5 rounded bg-red-100 text-red-700"
                        title={imp.ocr_error ?? 'OCR gagal'}
                      >OCR gagal</span>
                    );
                  }
                  return null;
                })()}
              </div>
            </div>
            <p className="text-xs text-muted-foreground">Diperbarui {timeAgo(d.updated_at)}</p>
          </Card>
        </Link>
      ))}
    </div>
  );
}
