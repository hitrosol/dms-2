import { useQuery } from '@tanstack/react-query';
import { fetchPartnerRoles } from '@/api/partners';
import { EmptyState } from '@/components/EmptyState';
import { Skeleton } from '@/ui/skeleton';
import { Card } from '@/ui/card';
import { ShieldCheck } from 'lucide-react';
import type { AttachedRole } from './types';

export function PartnerRolePanel({ partnerId }: { partnerId: number }) {
  const { data, isLoading, error } = useQuery({
    queryKey: ['partner', partnerId, 'role'],
    queryFn: () => fetchPartnerRoles(partnerId),
  });

  if (isLoading) return <Skeleton className="h-24 w-full" />;
  if (error) return <p className="text-sm text-destructive">Gagal memuat role.</p>;

  if (!data?.roles?.length) {
    return (
      <EmptyState
        icon={ShieldCheck}
        title="Belum ada role"
        description="Partner ini belum terhubung ke role apapun."
      />
    );
  }

  return (
    <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
      {data.roles.map((r: AttachedRole) => (
        <a key={r.code} href={r.profile_url}>
          <Card className="p-4 hover:border-primary hover:shadow-sm-soft transition">
            <h3 className="font-medium">{r.label}</h3>
            <p className="mt-1 text-xs font-mono text-muted-foreground">{r.code}</p>
          </Card>
        </a>
      ))}
    </div>
  );
}
