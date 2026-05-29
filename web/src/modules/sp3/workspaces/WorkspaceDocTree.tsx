// web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx
import { Link, useParams } from 'react-router-dom';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { FileText, Plus, Star } from 'lucide-react';
import { toast } from 'sonner';
import { fetchDocumentsInWorkspace } from '@/api/sp3-document';
import { favoriteDocument, unfavoriteDocument } from '@/api/sp3-favorite';
import { useAuth } from '@/app/auth/AuthContext';
import { useResolvedRoles, canWrite } from '@/modules/sp3/documents/hooks/useResolvedRoles';
import { CreateDocumentDialog } from '@/modules/sp3/documents/CreateDocumentDialog';
import { WorkflowStatusBadge } from '@/modules/sp3/documents/workflow/WorkflowStatusBadge';
import type { DocumentStatus } from '@/modules/sp3/documents/workflow/types';
import type { Document } from '@/modules/sp3/documents/types';
import { cn } from '@/lib/utils';

interface Props {
  workspaceId: number;
}

/**
 * Document tree shown inside an expanded workspace row in the sidebar.
 * Lazy-fetches documents for THIS workspace only when expanded.
 */
export function WorkspaceDocTree({ workspaceId }: Props) {
  const { user } = useAuth();
  const params = useParams();
  const activeDocId = params.docId ? Number(params.docId) : null;

  const rolesQuery = useResolvedRoles(workspaceId, user?.id);
  const canCreate = canWrite(rolesQuery.data?.roles);

  const qc = useQueryClient();
  const { data, isLoading, error } = useQuery({
    queryKey: ['sp3-documents', workspaceId],
    queryFn: () => fetchDocumentsInWorkspace(workspaceId),
  });

  const favoriteMut = useMutation({
    mutationFn: (d: Document) =>
      d.is_favorite ? unfavoriteDocument(d.id) : favoriteDocument(d.id),
    onMutate: async (d: Document) => {
      await qc.cancelQueries({ queryKey: ['sp3-documents', workspaceId] });
      const prev = qc.getQueryData<Document[]>(['sp3-documents', workspaceId]);
      qc.setQueryData<Document[]>(['sp3-documents', workspaceId], (old) =>
        (old ?? []).map((x) => (x.id === d.id ? { ...x, is_favorite: !x.is_favorite } : x)),
      );
      return { prev };
    },
    onError: (_e, _d, ctx) => {
      if (ctx?.prev) qc.setQueryData(['sp3-documents', workspaceId], ctx.prev);
      toast.error('Gagal mengubah favorit');
    },
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ['sp3-documents', workspaceId] });
      // Keep the sidebar FAVORITES section (favorited docs) in sync.
      qc.invalidateQueries({ queryKey: ['sp3-favorite-documents'] });
    },
  });

  if (isLoading) {
    return (
      <div className="text-xs text-muted-foreground italic px-3 py-1">Memuat...</div>
    );
  }

  if (error) {
    return (
      <div className="text-xs text-destructive italic px-3 py-1">Gagal memuat</div>
    );
  }

  const docs = data ?? [];

  return (
    <div className="text-xs text-muted-foreground">
      {docs.length === 0 ? (
        <div className="flex items-center gap-2 px-3 py-1 italic">
          <FileText className="w-3.5 h-3.5 shrink-0" />
          <span>Belum ada dokumen</span>
        </div>
      ) : (
        docs.map((d) => (
          <Link
            key={d.id}
            to={`/sp3/workspaces/${workspaceId}/doc/${d.id}`}
            className={cn(
              'flex items-center gap-2 px-3 py-1 transition-colors',
              activeDocId === d.id
                ? 'bg-accent text-accent-foreground font-medium'
                : 'hover:bg-muted/50',
            )}
            title={d.document_number ? `${d.document_number} — ${d.title}` : d.title}
          >
            <FileText className="w-3.5 h-3.5 shrink-0" />
            <span className="truncate flex-1">
              {d.document_number && (
                <span className="font-mono text-xs text-muted-foreground mr-1.5">
                  {d.document_number}
                </span>
              )}
              {d.title}
            </span>
            <WorkflowStatusBadge status={d.status as DocumentStatus} size="sm" />
            <button
              type="button"
              onClick={(e) => {
                e.preventDefault();
                e.stopPropagation();
                favoriteMut.mutate(d);
              }}
              className="shrink-0 p-0.5 rounded hover:bg-muted"
              aria-label={d.is_favorite ? 'Hapus dari favorit' : 'Tambah ke favorit'}
              title={d.is_favorite ? 'Hapus dari favorit' : 'Tambah ke favorit'}
            >
              <Star
                className={cn(
                  'w-3.5 h-3.5',
                  d.is_favorite
                    ? 'fill-warning text-warning'
                    : 'text-muted-foreground/40 hover:text-muted-foreground',
                )}
              />
            </button>
          </Link>
        ))
      )}
      {canCreate && (
        <CreateDocumentDialog
          workspaceId={workspaceId}
          trigger={
            <button
              className="w-full flex items-center gap-2 px-3 py-1 text-left hover:bg-muted/50 transition-colors"
              type="button"
            >
              <Plus className="w-3.5 h-3.5 shrink-0" />
              <span>+ Dokumen Baru</span>
            </button>
          }
        />
      )}
    </div>
  );
}
