import { useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { fetchWorkspace } from '../../../api/sp3-workspace';
import { MemberPanel } from './MemberPanel';
import { TeamPanel } from './TeamPanel';

type Tab = 'overview' | 'members' | 'teams' | 'settings';

export function WorkspaceDetail() {
  const { id } = useParams<{ id: string }>();
  const wsId = Number(id);
  const [tab, setTab] = useState<Tab>('overview');

  const { data: ws, isLoading, error } = useQuery({
    queryKey: ['sp3-workspace', wsId],
    queryFn: () => fetchWorkspace(wsId),
    enabled: !Number.isNaN(wsId),
  });

  if (isLoading) return <div className="p-6">Memuat…</div>;
  if (error || !ws) return <div className="p-6 text-red-600">Tidak ditemukan</div>;

  return (
    <div>
      <div className="border-b">
        <div className="px-6 pt-4">
          <Link to="/sp3/workspaces" className="text-sm text-blue-600 hover:underline">← Workspace</Link>
          <h1 className="text-2xl font-semibold mt-1">{ws.name}</h1>
          <div className="text-sm text-gray-600 font-mono">{ws.slug}</div>
          {ws.description && <p className="text-gray-700 mt-2">{ws.description}</p>}
        </div>
        <div className="px-6 mt-4 flex gap-1 -mb-px">
          {(['overview', 'members', 'teams', 'settings'] as Tab[]).map((t) => (
            <button key={t} onClick={() => setTab(t)}
              className={`px-4 py-2 text-sm border-b-2 ${
                tab === t
                  ? 'border-blue-600 text-blue-600 font-medium'
                  : 'border-transparent text-gray-600 hover:text-gray-900'
              }`}>
              {labelFor(t)}
            </button>
          ))}
        </div>
      </div>

      <div className="p-6">
        {tab === 'overview' && (
          <div className="text-gray-600">
            <p>Dokumen akan tampil di sini setelah modul document selesai dibangun (Plan 2).</p>
            <p className="mt-2 text-sm">Pola penomoran: <code className="bg-gray-100 px-2 py-1 rounded">{ws.numbering_pattern}</code></p>
          </div>
        )}
        {tab === 'members' && <MemberPanel workspaceId={wsId} />}
        {tab === 'teams' && <TeamPanel workspaceId={wsId} />}
        {tab === 'settings' && <div className="text-gray-500 italic">Settings panel — Plan berikutnya.</div>}
      </div>
    </div>
  );
}

function labelFor(t: Tab): string {
  return { overview: 'Overview', members: 'Members & Roles', teams: 'Teams', settings: 'Settings' }[t];
}
