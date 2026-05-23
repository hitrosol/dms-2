import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { fetchPartners } from '@/api/partners';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Button } from '@/ui/button';
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/ui/select';
import { DataTable, type DataTableColumn } from '@/components/DataTable';
import { StatusBadge } from '@/components/StatusBadge';
import { Skeleton } from '@/ui/skeleton';
import { EmptyState } from '@/components/EmptyState';
import { Building2, Plus } from 'lucide-react';
import type { Partner } from './types';

type Kind = 'all' | 'person' | 'organization';

export function PartnerList() {
  const [kind, setKind] = useState<Kind>('all');
  const { data, isLoading } = useQuery({
    queryKey: ['partner', 'list', kind],
    queryFn: () => fetchPartners({ kind: kind === 'all' ? undefined : kind }),
  });

  const columns: DataTableColumn<Partner>[] = [
    { key: 'name', header: 'Nama', cell: (p) => (
      <Link to={`/admin/partner/${p.id}`} className="font-medium text-primary hover:underline">
        {p.name}
      </Link>
    ) },
    { key: 'kind', header: 'Tipe', cell: (p) => (
      <span className="text-sm capitalize">{p.kind}</span>
    ) },
    { key: 'email', header: 'Email', cell: (p) => (
      <span className="text-sm text-muted-foreground">{p.email || '—'}</span>
    ) },
    { key: 'active', header: 'Status', cell: (p) => (
      <StatusBadge status={p.active ? 'aktif' : 'nonaktif'} />
    ) },
  ];

  return (
    <PageContainer>
      <PageHeader
        title="Partner"
        subtitle="Daftar individu dan organisasi yang terhubung dengan sistem."
        action={
          <Button asChild>
            <Link to="/admin/partner/new"><Plus className="w-4 h-4 mr-2" /> Partner Baru</Link>
          </Button>
        }
      />
      <Card>
        <div className="px-4 py-3 border-b border-border flex items-center gap-2">
          <Select value={kind} onValueChange={(v) => setKind(v as Kind)}>
            <SelectTrigger className="w-48">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">Semua</SelectItem>
              <SelectItem value="person">Person</SelectItem>
              <SelectItem value="organization">Organization</SelectItem>
            </SelectContent>
          </Select>
        </div>
        {isLoading ? (
          <div className="p-6 space-y-3">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="h-10 w-full" />
            ))}
          </div>
        ) : (data ?? []).length === 0 ? (
          <EmptyState
            icon={Building2}
            title="Belum ada partner"
            description="Tambah partner pertama untuk mulai mengelola data."
            cta={
              <Button asChild>
                <Link to="/admin/partner/new">Partner Baru</Link>
              </Button>
            }
          />
        ) : (
          <DataTable
            columns={columns}
            data={data ?? []}
            rowKey={(p) => p.id}
          />
        )}
      </Card>
    </PageContainer>
  );
}
