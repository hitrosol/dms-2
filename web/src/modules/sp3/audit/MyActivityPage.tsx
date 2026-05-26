import { useState } from 'react';
import { Link } from 'react-router-dom';
import { ChevronLeft } from 'lucide-react';
import { useAuth } from '@/app/auth/AuthContext';
import { PageContainer } from '@/components/PageContainer';
import { Button } from '@/ui/button';
import { Skeleton } from '@/ui/skeleton';
import type { AuditListFilter } from '@/api/sp3-audit';
import { useAuditQuery } from './useAuditQuery';
import { AuditEntryRow } from './AuditEntryRow';
import { AuditFilterBar } from './AuditFilterBar';

export function MyActivityPage() {
  const { user } = useAuth();
  const myId = user?.id ?? 0;
  const [filter, setFilter] = useState<AuditListFilter>({
    actor_user_id: myId, limit: 50,
  });
  const q = useAuditQuery(filter);

  return (
    <PageContainer>
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b mb-4">
        <Link to="/sp3" className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
          <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
        </Link>
      </header>
      <h1 className="text-2xl font-semibold mb-4">Aktivitas Saya</h1>
      <div className="mb-6">
        <AuditFilterBar
          filter={filter}
          onChange={(next) => setFilter({ ...next, actor_user_id: myId })}
          showCategory
          showDateRange
        />
      </div>
      {q.isLoading && (
        <div className="space-y-2">
          {Array.from({ length: 6 }).map((_, i) => <Skeleton key={i} className="h-12" />)}
        </div>
      )}
      {q.isError && <div className="text-destructive">Gagal memuat aktivitas</div>}
      {!q.isLoading && q.entries.length === 0 && (
        <div className="text-center text-sm text-muted-foreground p-12">
          Belum ada aktivitas.
        </div>
      )}
      <div className="divide-y">
        {q.entries.map((e) => <AuditEntryRow key={e.id} entry={e} hideActor />)}
      </div>
      {q.hasMore && (
        <div className="mt-4 text-center">
          <Button variant="outline" onClick={() => q.loadMore()} disabled={q.isFetchingMore}>
            {q.isFetchingMore ? 'Memuat…' : 'Muat lebih banyak'}
          </Button>
        </div>
      )}
    </PageContainer>
  );
}
