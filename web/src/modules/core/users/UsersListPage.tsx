import { useState, useMemo } from 'react';
import { useUsers } from './api';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Button } from '@/ui/button';
import { DataTable, type DataTableColumn } from '@/components/DataTable';
import { StatusBadge } from '@/components/StatusBadge';
import { Skeleton } from '@/ui/skeleton';
import { EmptyState } from '@/components/EmptyState';
import { UserPlus, Users as UsersIcon } from 'lucide-react';
import type { User } from './api';
import { CreateUserDialog } from './CreateUserDialog';

export function UsersListPage() {
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');
  const { data, isLoading, error } = useUsers(page, 20);

  const filtered = useMemo(() => {
    const items = data?.items ?? [];
    if (!search.trim()) return items;
    const q = search.toLowerCase();
    return items.filter((u) => u.username.toLowerCase().includes(q));
  }, [data, search]);

  const columns: DataTableColumn<User>[] = [
    { key: 'id', header: 'ID', cell: (u) => <span className="font-mono text-xs text-muted-foreground">#{u.id}</span>, className: 'w-16' },
    { key: 'username', header: 'Username', cell: (u) => <span className="font-medium">{u.username}</span> },
    { key: 'active', header: 'Status', cell: (u) => <StatusBadge status={u.active ? 'aktif' : 'nonaktif'} /> },
    { key: 'mustChangePw', header: 'Wajib Ubah PW', cell: (u) => u.must_change_password ? 'Ya' : '—' },
  ];

  return (
    <PageContainer>
      <PageHeader
        title="Users"
        subtitle="Kelola user dan akses ke modul."
        action={
          <CreateUserDialog
            trigger={
              <Button>
                <UserPlus className="w-4 h-4 mr-2" /> User Baru
              </Button>
            }
          />
        }
      />
      <Card>
        {isLoading ? (
          <div className="p-6 space-y-3">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="h-10 w-full" />
            ))}
          </div>
        ) : error ? (
          <div className="p-6 text-destructive text-sm">
            Gagal memuat: {String(error)}
          </div>
        ) : (data?.items ?? []).length === 0 ? (
          <EmptyState
            icon={UsersIcon}
            title="Belum ada user"
            description="Tambah user pertama untuk mulai memberi akses."
          />
        ) : (
          <DataTable
            columns={columns}
            data={filtered}
            rowKey={(u) => u.id}
            searchValue={search}
            onSearchChange={setSearch}
            searchPlaceholder="Cari username..."
            footer={
              <div className="flex justify-between items-center text-xs text-muted-foreground">
                <span>
                  Halaman {data?.meta.page} dari {data?.meta.total_pages ?? 1} · {data?.meta.total} user
                </span>
                <div className="flex gap-1">
                  <Button
                    variant="outline" size="sm"
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                    disabled={page === 1}
                  >
                    Prev
                  </Button>
                  <Button
                    variant="outline" size="sm"
                    onClick={() => setPage((p) => p + 1)}
                    disabled={page >= (data?.meta.total_pages ?? 1)}
                  >
                    Next
                  </Button>
                </div>
              </div>
            }
          />
        )}
      </Card>
    </PageContainer>
  );
}
