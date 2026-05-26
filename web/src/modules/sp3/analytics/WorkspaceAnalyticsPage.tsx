import { useParams, Link } from 'react-router-dom';
import { ChevronLeft } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { AnalyticsDashboard } from './AnalyticsDashboard';

export function WorkspaceAnalyticsPage() {
  const { id } = useParams<{ id: string }>();
  const workspaceId = Number(id);

  return (
    <PageContainer>
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b mb-4">
        <Link
          to={`/sp3/workspaces/${workspaceId}`}
          className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground"
        >
          <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
        </Link>
      </header>
      <h1 className="text-2xl font-semibold mb-4">Analytics Workspace</h1>
      <AnalyticsDashboard workspaceId={workspaceId} />
    </PageContainer>
  );
}
