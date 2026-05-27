import { useSearchParams, Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { FileText, FileType2, Folder, X, FileType2 as TypeIcon, CircleDot } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Badge } from '@/ui/badge';
import { Skeleton } from '@/ui/skeleton';
import { useGlobalSearch } from './useSearchQuery';
import { fetchWorkspaces } from '@/api/sp3-workspace';

const TYPE_LABEL: Record<string, string> = {
  kebijakan: 'Kebijakan',
  sop: 'SOP',
  juknis: 'Juknis',
};

const STATUS_LABEL: Record<string, string> = {
  draft: 'Draft',
  in_review: 'Review',
  approved: 'Approved',
  published: 'Published',
  rejected: 'Rejected',
};

export function GlobalSearchPage() {
  const [params, setParams] = useSearchParams();
  const q = params.get('q') ?? '';
  const typeFilter = params.get('type') ?? '';
  const statusFilter = params.get('status') ?? '';
  const workspaceFilter = Number(params.get('workspace') ?? 0) || 0;

  const wsQuery = useQuery({ queryKey: ['sp3-workspaces'], queryFn: fetchWorkspaces, staleTime: 5 * 60_000 });
  const workspaceName = workspaceFilter
    ? wsQuery.data?.find((w) => w.id === workspaceFilter)?.name ?? `#${workspaceFilter}`
    : '';

  const query = useGlobalSearch(q, {
    type: typeFilter || undefined,
    status: statusFilter || undefined,
    workspace: workspaceFilter || undefined,
  });

  const removeFilter = (key: 'type' | 'status' | 'workspace') => {
    const next = new URLSearchParams(params);
    next.delete(key);
    setParams(next, { replace: true });
  };

  const activeFilters: { key: 'type' | 'status' | 'workspace'; label: string; icon: React.ReactNode }[] = [];
  if (typeFilter)      activeFilters.push({ key: 'type',      label: `Tipe: ${TYPE_LABEL[typeFilter] ?? typeFilter}`, icon: <TypeIcon className="h-3 w-3" /> });
  if (statusFilter)    activeFilters.push({ key: 'status',    label: `Status: ${STATUS_LABEL[statusFilter] ?? statusFilter}`, icon: <CircleDot className="h-3 w-3" /> });
  if (workspaceFilter) activeFilters.push({ key: 'workspace', label: `Workspace: ${workspaceName}`, icon: <Folder className="h-3 w-3" /> });

  return (
    <PageContainer>
      <h1 className="text-2xl font-semibold mb-2">
        Cari: <span className="font-mono text-base">{q}</span>
      </h1>
      <p className="text-sm text-muted-foreground mb-4">
        Mencari di semua workspace yang Anda ikuti.
      </p>

      {activeFilters.length > 0 && (
        <div className="mb-4 flex flex-wrap items-center gap-2">
          <span className="text-xs text-muted-foreground">Filter aktif:</span>
          {activeFilters.map((f) => (
            <Badge key={f.key} variant="secondary" className="gap-1 pl-2 pr-1 py-0.5 text-xs">
              {f.icon}
              <span>{f.label}</span>
              <button
                onClick={() => removeFilter(f.key)}
                aria-label={`Hapus ${f.label}`}
                className="ml-0.5 rounded-sm hover:bg-background/80 p-0.5"
              >
                <X className="h-3 w-3" />
              </button>
            </Badge>
          ))}
        </div>
      )}

      {q.trim().length < 2 && (
        <div className="text-center text-sm text-muted-foreground p-12">
          Ketik minimal 2 karakter untuk mencari.
        </div>
      )}
      {query.isLoading && (
        <div className="space-y-2">
          {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-20" />)}
        </div>
      )}
      {query.isError && <div className="text-destructive">Gagal mencari</div>}
      {query.data && query.data.length === 0 && q.trim().length >= 2 && (
        <div className="text-center text-sm text-muted-foreground p-12">
          Tidak ada hasil untuk "{q}"
          {activeFilters.length > 0 && ' dengan filter di atas'}
        </div>
      )}

      <div className="space-y-3">
        {query.data?.map((h) => (
          <Link key={`${h.workspace_id}-${h.document_id}`} to={`/sp3/workspaces/${h.workspace_id}/doc/${h.document_id}`}>
            <Card className="p-4 hover:shadow-md transition-shadow cursor-pointer">
              <div className="flex items-start gap-3">
                {h.has_pdf ? <FileType2 className="h-5 w-5 text-muted-foreground mt-0.5" /> :
                             <FileText className="h-5 w-5 text-muted-foreground mt-0.5" />}
                <div className="flex-1 min-w-0">
                  <div className="font-medium">{h.title}</div>
                  <div className="mt-1 flex gap-2 items-center flex-wrap text-xs">
                    <Badge variant="outline" className="uppercase">{TYPE_LABEL[h.type] ?? h.type}</Badge>
                    {h.document_number && <span className="font-mono text-muted-foreground">{h.document_number}</span>}
                    <span className="text-muted-foreground">{h.status}</span>
                    {h.has_pdf && <Badge variant="secondary" className="text-[10px]">PDF asli</Badge>}
                    {h.workspace_name && (
                      <span className="inline-flex items-center gap-1 text-muted-foreground">
                        <Folder className="h-3 w-3" />
                        {h.workspace_name}
                      </span>
                    )}
                  </div>
                  {h.snippet && (
                    <div
                      className="mt-2 text-sm text-muted-foreground line-clamp-2"
                      dangerouslySetInnerHTML={{ __html: h.snippet }}
                    />
                  )}
                </div>
              </div>
            </Card>
          </Link>
        ))}
      </div>
    </PageContainer>
  );
}
