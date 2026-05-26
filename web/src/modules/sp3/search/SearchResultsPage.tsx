import { useState } from 'react';
import { useParams, useSearchParams, Link } from 'react-router-dom';
import { ChevronLeft, FileText, FileType2 } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Badge } from '@/ui/badge';
import { Skeleton } from '@/ui/skeleton';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/ui/select';
import { useSearchQuery } from './useSearchQuery';

const TYPE_LABEL: Record<string, string> = {
  kebijakan: 'Kebijakan',
  sop: 'SOP',
  juknis: 'Juknis',
};

export function SearchResultsPage() {
  const { id } = useParams<{ id: string }>();
  const workspaceId = Number(id);
  const [params] = useSearchParams();
  const q = params.get('q') ?? '';
  const [typeFilter, setTypeFilter] = useState<string>('_all');

  const query = useSearchQuery(workspaceId, q, typeFilter === '_all' ? null : typeFilter);

  return (
    <PageContainer>
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b mb-4 flex items-center gap-3">
        <Link to={`/sp3/workspaces/${workspaceId}`} className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
          <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
        </Link>
      </header>

      <h1 className="text-2xl font-semibold mb-2">Cari: <span className="font-mono text-base">{q}</span></h1>

      <div className="mb-6 flex items-center gap-3">
        <Select value={typeFilter} onValueChange={setTypeFilter}>
          <SelectTrigger className="w-40"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="_all">Semua tipe</SelectItem>
            <SelectItem value="kebijakan">Kebijakan</SelectItem>
            <SelectItem value="sop">SOP</SelectItem>
            <SelectItem value="juknis">Juknis</SelectItem>
          </SelectContent>
        </Select>
      </div>

      {query.isLoading && (
        <div className="space-y-2">
          {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-20" />)}
        </div>
      )}
      {query.isError && <div className="text-destructive">Gagal mencari</div>}
      {query.data && query.data.length === 0 && (
        <div className="text-center text-sm text-muted-foreground p-12">
          Tidak ada hasil untuk "{q}"
        </div>
      )}
      <div className="space-y-3">
        {query.data?.map((h) => (
          <Link key={h.document_id} to={`/sp3/workspaces/${workspaceId}/doc/${h.document_id}`}>
            <Card className="p-4 hover:shadow-md transition-shadow cursor-pointer">
              <div className="flex items-start gap-3">
                {h.has_pdf ? <FileType2 className="h-5 w-5 text-muted-foreground mt-0.5" /> :
                             <FileText className="h-5 w-5 text-muted-foreground mt-0.5" />}
                <div className="flex-1 min-w-0">
                  <div className="font-medium">{h.title}</div>
                  <div className="mt-1 flex gap-2 items-center text-xs">
                    <Badge variant="outline" className="uppercase">{TYPE_LABEL[h.type] ?? h.type}</Badge>
                    {h.document_number && <span className="font-mono text-muted-foreground">{h.document_number}</span>}
                    <span className="text-muted-foreground">{h.status}</span>
                    {h.has_pdf && <Badge variant="secondary" className="text-[10px]">PDF asli</Badge>}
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
