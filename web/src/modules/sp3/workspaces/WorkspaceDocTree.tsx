// web/src/modules/sp3/workspaces/WorkspaceDocTree.tsx
import { Link, useParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { FileText, Plus } from 'lucide-react';
import { fetchDocumentsInWorkspace } from '@/api/sp3-document';
import { useAuth } from '@/app/auth/AuthContext';
import { useResolvedRoles, canWrite } from '@/modules/sp3/documents/hooks/useResolvedRoles';
import { CreateDocumentDialog } from '@/modules/sp3/documents/CreateDocumentDialog';
import { WorkflowStatusBadge } from '@/modules/sp3/documents/workflow/WorkflowStatusBadge';
import type { DocumentStatus } from '@/modules/sp3/documents/workflow/types';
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

  const { data, isLoading, error } = useQuery({
    queryKey: ['sp3-documents', workspaceId],
    queryFn: () => fetchDocumentsInWorkspace(workspaceId),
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
