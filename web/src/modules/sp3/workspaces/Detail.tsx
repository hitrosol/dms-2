import { useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { ChevronLeft } from 'lucide-react';
import { fetchWorkspace } from '@/api/sp3-workspace';
import { MemberPanel } from './MemberPanel';
import { TeamPanel } from './TeamPanel';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/ui/tabs';
import { Skeleton } from '@/ui/skeleton';

export function WorkspaceDetail() {
  const { id } = useParams<{ id: string }>();
  const wsId = Number(id);
  const [tab, setTab] = useState('overview');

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

  return (
    <PageContainer>
      <Link to="/sp3/workspaces" className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
        <ChevronLeft className="w-4 h-4" /> Workspace
      </Link>
      <div className="flex items-start gap-3">
        <div className="w-12 h-12 rounded-xl bg-accent text-accent-foreground flex items-center justify-center font-semibold">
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
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="overview">Overview</TabsTrigger>
          <TabsTrigger value="members">Members &amp; Roles</TabsTrigger>
          <TabsTrigger value="teams">Teams</TabsTrigger>
          <TabsTrigger value="settings">Settings</TabsTrigger>
        </TabsList>
        <TabsContent value="overview">
          <Card className="p-6">
            <p className="text-sm text-muted-foreground">
              Dokumen akan tampil di sini setelah modul document selesai dibangun (Plan 2).
            </p>
            <p className="mt-3 text-sm">
              Pola penomoran:{' '}
              <code className="bg-muted px-2 py-1 rounded font-mono text-xs">
                {ws.numbering_pattern}
              </code>
            </p>
          </Card>
        </TabsContent>
        <TabsContent value="members">
          <Card className="p-6">
            <MemberPanel workspaceId={wsId} />
          </Card>
        </TabsContent>
        <TabsContent value="teams">
          <Card className="p-6">
            <TeamPanel workspaceId={wsId} />
          </Card>
        </TabsContent>
        <TabsContent value="settings">
          <Card className="p-6">
            <p className="text-sm text-muted-foreground italic">Settings panel — Plan berikutnya.</p>
          </Card>
        </TabsContent>
      </Tabs>
    </PageContainer>
  );
}
