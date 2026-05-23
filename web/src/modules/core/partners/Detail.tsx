import { useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { ChevronLeft } from 'lucide-react';
import { fetchPartner } from '@/api/partners';
import { PartnerRolePanel } from './RolePanel';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/ui/tabs';
import { Skeleton } from '@/ui/skeleton';
import { Badge } from '@/ui/badge';
import type { Partner } from './types';

export function PartnerDetail() {
  const { id } = useParams<{ id: string }>();
  const partnerId = Number(id);
  const [tab, setTab] = useState('identity');

  const { data: p, isLoading } = useQuery({
    queryKey: ['partner', partnerId],
    queryFn: () => fetchPartner(partnerId),
    enabled: !isNaN(partnerId),
  });

  if (isLoading) {
    return (
      <PageContainer>
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-64 w-full" />
      </PageContainer>
    );
  }
  if (!p) {
    return (
      <PageContainer>
        <p className="text-destructive">Partner tidak ditemukan.</p>
      </PageContainer>
    );
  }

  return (
    <PageContainer>
      <Link to="/admin/partner" className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
        <ChevronLeft className="w-4 h-4" /> Partner
      </Link>
      <div className="flex items-start justify-between gap-4">
        <div className="min-w-0">
          <h1 className="text-2xl font-semibold flex items-center gap-2">
            {p.name}
            <Badge variant="outline" className="capitalize">{p.kind}</Badge>
          </h1>
          {p.email && (
            <p className="mt-1 text-sm text-muted-foreground">{p.email}</p>
          )}
        </div>
      </div>
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="identity">Identitas</TabsTrigger>
          <TabsTrigger value="role">Role</TabsTrigger>
        </TabsList>
        <TabsContent value="identity">
          <Card className="p-6">
            <Identity p={p} />
          </Card>
        </TabsContent>
        <TabsContent value="role">
          <Card className="p-6">
            <PartnerRolePanel partnerId={partnerId} />
          </Card>
        </TabsContent>
      </Tabs>
    </PageContainer>
  );
}

function Identity({ p }: { p: Partner }) {
  return (
    <dl className="grid grid-cols-1 sm:grid-cols-2 gap-y-3 gap-x-6 text-sm">
      <Field label="Nama" value={p.name} />
      <Field label="Email" value={p.email} />
      <Field label="Telepon" value={p.phone} />
      <Field label="NPWP" value={p.tax_id} />
      {p.kind === 'person' && (
        <>
          <Field label="NIK" value={p.national_id} />
          <Field label="Gender" value={p.gender} />
          <Field label="Tanggal Lahir" value={p.birth_date} />
          <Field label="Tempat Lahir" value={p.birth_place} />
        </>
      )}
      {p.kind === 'organization' && (
        <>
          <Field label="Bentuk Hukum" value={p.legal_form} />
          <Field label="No. Registrasi" value={p.registration_no} />
          <Field label="Tanggal Berdiri" value={p.established_at} />
        </>
      )}
    </dl>
  );
}

function Field({ label, value }: { label: string; value?: string | null }) {
  return (
    <div>
      <dt className="text-xs text-muted-foreground font-medium uppercase tracking-wide">{label}</dt>
      <dd className="mt-0.5 text-foreground">{value || <span className="text-muted-foreground">—</span>}</dd>
    </div>
  );
}
