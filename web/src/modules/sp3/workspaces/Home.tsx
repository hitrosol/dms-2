import { useState, useEffect } from 'react';
import { useParams, Link, useSearchParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { Plus, Settings as SettingsIcon, Upload } from 'lucide-react';
import { ImportDialog } from '../import/ImportDialog';
import { fetchWorkspace } from '@/api/sp3-workspace';
import { PageContainer } from '@/components/PageContainer';
import { Button } from '@/ui/button';
import { Skeleton } from '@/ui/skeleton';
import { useAuth } from '@/app/auth/AuthContext';
import { useResolvedRoles, canWrite } from '@/modules/sp3/documents/hooks/useResolvedRoles';
import { CreateDocumentDialog } from '@/modules/sp3/documents/CreateDocumentDialog';
import { DocumentList } from '@/modules/sp3/documents/DocumentList';
import { SearchBar } from '../search/SearchBar';

export function Home() {
  const { id } = useParams<{ id: string }>();
  const wsId = Number(id);
  const { user } = useAuth();
  const rolesQuery = useResolvedRoles(wsId, user?.id);
  const [importOpen, setImportOpen] = useState(false);
  const [params, setParams] = useSearchParams();

  useEffect(() => {
    if (params.get('import') === '1') {
      setImportOpen(true);
      params.delete('import');
      setParams(params, { replace: true });
    }
  }, [params, setParams]);

  const { data: ws, isLoading, error } = useQuery({
    queryKey: ['sp3-workspace', wsId],
    queryFn: () => fetchWorkspace(wsId),
    enabled: !Number.isNaN(wsId),
  });

  if (isLoading) {
    return (
      <PageContainer>
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-32 w-full" />
      </PageContainer>
    );
  }
  if (error || !ws) {
    return (
      <PageContainer>
        <p className="text-sm text-destructive">Workspace tidak ditemukan.</p>
      </PageContainer>
    );
  }

  const userCanWrite = canWrite(rolesQuery.data?.roles);

  return (
    <PageContainer>
      <div className="flex items-start justify-between gap-4">
        <div className="flex items-start gap-3 min-w-0">
          <div className="w-12 h-12 rounded-xl bg-accent text-accent-foreground flex items-center justify-center font-semibold shrink-0">
            {ws.name.slice(0, 2).toUpperCase()}
          </div>
          <div className="min-w-0 flex-1">
            <h1 className="text-2xl font-semibold">{ws.name}</h1>
            <div className="mt-1 text-sm text-muted-foreground font-mono">{ws.slug}</div>
            {ws.description && (
              <p className="mt-2 text-sm text-foreground/80">{ws.description}</p>
            )}
          </div>
        </div>
        <div className="flex items-center gap-2 shrink-0">
          {userCanWrite && (
            <CreateDocumentDialog
              workspaceId={ws.id}
              trigger={
                <Button>
                  <Plus className="w-4 h-4 mr-2" /> Dokumen Baru
                </Button>
              }
            />
          )}
          {userCanWrite && (
            <Button variant="outline" onClick={() => setImportOpen(true)}>
              <Upload className="w-4 h-4 mr-2" /> Import PDF
            </Button>
          )}
          <Button asChild variant="outline">
            <Link to={`/sp3/workspaces/${ws.id}/settings`}>
              <SettingsIcon className="w-4 h-4 mr-2" /> Settings
            </Link>
          </Button>
        </div>
      </div>

      <div className="mt-6 mb-4">
        <SearchBar workspaceId={ws.id} />
      </div>

      <DocumentList workspaceId={ws.id} canCreate={userCanWrite} />
      <ImportDialog open={importOpen} onOpenChange={setImportOpen} workspaceId={ws.id} />
    </PageContainer>
  );
}
