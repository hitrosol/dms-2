import { useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { ChevronLeft } from 'lucide-react';
import { fetchWorkspace } from '@/api/sp3-workspace';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/ui/tabs';
import { Skeleton } from '@/ui/skeleton';
import { MemberPanel } from './MemberPanel';
import { TeamPanel } from './TeamPanel';

export function Settings() {
  const { id } = useParams<{ id: string }>();
  const wsId = Number(id);
  const [tab, setTab] = useState('members');

  const { data: ws, isLoading, error } = useQuery({
    queryKey: ['sp3-workspace', wsId],
    queryFn: () => fetchWorkspace(wsId),
    enabled: !Number.isNaN(wsId),
  });

  if (isLoading) {
    return (
      <PageContainer>
        <Skeleton className="h-8 w-48" />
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
      <Link
        to={`/sp3/workspaces/${ws.id}`}
        className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1"
      >
        <ChevronLeft className="w-4 h-4" /> {ws.name}
      </Link>
      <PageHeader
        title="Settings"
        subtitle={`Pengaturan untuk workspace "${ws.name}".`}
      />
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="members">Members &amp; Roles</TabsTrigger>
          <TabsTrigger value="teams">Teams</TabsTrigger>
          <TabsTrigger value="general">General</TabsTrigger>
        </TabsList>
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
        <TabsContent value="general">
          <Card className="p-6">
            <p className="text-sm text-muted-foreground italic">
              General form — coming in Task 11.
            </p>
          </Card>
        </TabsContent>
      </Tabs>
    </PageContainer>
  );
}
