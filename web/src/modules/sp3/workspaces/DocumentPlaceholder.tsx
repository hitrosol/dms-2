import { useParams, Link } from 'react-router-dom';
import { ChevronLeft, FileText } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { EmptyState } from '@/components/EmptyState';

export function DocumentPlaceholder() {
  const { id, docId } = useParams<{ id: string; docId: string }>();

  return (
    <PageContainer>
      <Link
        to={`/sp3/workspaces/${id}`}
        className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1"
      >
        <ChevronLeft className="w-4 h-4" /> Workspace
      </Link>
      <EmptyState
        icon={FileText}
        title={`Dokumen #${docId}`}
        description="Editor akan tersedia di Plan 2 (TipTap rich text + diagram embed)."
      />
    </PageContainer>
  );
}
