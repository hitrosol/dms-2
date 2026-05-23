import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { FileText, ChevronRight, Plus } from 'lucide-react';
import { fetchWorkspaces } from '@/api/sp3-workspace';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Button } from '@/ui/button';
import { EmptyState } from '@/components/EmptyState';
import { Skeleton } from '@/ui/skeleton';

export function WorkspaceList() {
  const { data, isLoading, error } = useQuery({
    queryKey: ['sp3-workspaces'],
    queryFn: fetchWorkspaces,
  });

  return (
    <PageContainer>
      <PageHeader
        title="Workspace"
        subtitle="Kelola panduan per divisi atau topik."
        action={
          <Button asChild>
            <Link to="/sp3/workspaces/new">
              <Plus className="w-4 h-4 mr-2" /> Workspace Baru
            </Link>
          </Button>
        }
      />
      <Card>
        {isLoading ? (
          <div className="p-6 space-y-3">
            {Array.from({ length: 3 }).map((_, i) => (
              <Skeleton key={i} className="h-14 w-full" />
            ))}
          </div>
        ) : error ? (
          <div className="p-6 text-sm text-destructive">
            Gagal memuat: {(error as Error).message}
          </div>
        ) : !data || data.length === 0 ? (
          <EmptyState
            icon={FileText}
            title="Belum ada workspace"
            description="Buat workspace pertama untuk mulai mengelola panduan."
            cta={
              <Button asChild>
                <Link to="/sp3/workspaces/new">Workspace Baru</Link>
              </Button>
            }
          />
        ) : (
          <ul className="divide-y divide-border">
            {data.map((ws) => (
              <li key={ws.id}>
                <Link
                  to={`/sp3/workspaces/${ws.id}`}
                  className="flex items-center gap-3 px-5 py-4 hover:bg-muted/50 transition-colors"
                >
                  <div className="w-10 h-10 rounded-lg bg-accent text-accent-foreground flex items-center justify-center font-semibold text-sm">
                    {ws.name.slice(0, 2).toUpperCase()}
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="font-medium text-foreground truncate">{ws.name}</div>
                    <div className="text-xs text-muted-foreground font-mono mt-0.5">
                      {ws.slug}
                      {ws.description && <span className="ml-2 font-sans">· {ws.description}</span>}
                    </div>
                  </div>
                  <ChevronRight className="w-4 h-4 text-muted-foreground shrink-0" />
                </Link>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </PageContainer>
  );
}
