import { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import {
  fetchTeams, createTeam, deleteTeam,
  fetchTeamMembers, addTeamMember, removeTeamMember,
} from '../../../api/sp3-team';

interface Props { workspaceId: number; }

export function TeamPanel({ workspaceId }: Props) {
  const qc = useQueryClient();
  const teams = useQuery({
    queryKey: ['sp3-teams', workspaceId],
    queryFn: () => fetchTeams(workspaceId),
  });

  const [newName, setNewName] = useState('');
  const [expanded, setExpanded] = useState<number | null>(null);

  const createMut = useMutation({
    mutationFn: (name: string) => createTeam(workspaceId, name),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-teams', workspaceId] }); setNewName(''); },
  });
  const delMut = useMutation({
    mutationFn: (id: number) => deleteTeam(workspaceId, id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-teams', workspaceId] }),
  });

  return (
    <div>
      <h2 className="text-lg font-semibold mb-2">Teams</h2>
      <p className="text-sm text-gray-600 mb-3">
        Team scope per-workspace. Pakai team untuk grant role ke kelompok user sekaligus
        (mis. semua "QA Team" jadi Reviewer).
      </p>
      <div className="flex gap-2 mb-3">
        <input value={newName} onChange={(e) => setNewName(e.target.value)}
          placeholder="Nama team baru" className="border rounded px-3 py-1 flex-1 max-w-sm" />
        <button onClick={() => { if (newName.trim()) createMut.mutate(newName.trim()); }}
          className="px-3 py-1 bg-blue-600 text-white rounded text-sm">+ Team</button>
      </div>

      {(teams.data ?? []).length === 0 ? (
        <div className="text-gray-500 italic">Belum ada team.</div>
      ) : (
        <ul className="border rounded divide-y">
          {(teams.data ?? []).map((t) => (
            <li key={t.id} className="p-3">
              <div className="flex items-center justify-between">
                <button onClick={() => setExpanded(expanded === t.id ? null : t.id)}
                  className="font-medium hover:underline">
                  {expanded === t.id ? '▾' : '▸'} {t.name}
                </button>
                <button onClick={() => delMut.mutate(t.id)}
                  className="text-red-600 text-xs hover:underline">Hapus</button>
              </div>
              {expanded === t.id && (
                <TeamMembersInner workspaceId={workspaceId} teamId={t.id} />
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

interface MembersInnerProps { workspaceId: number; teamId: number; }

function TeamMembersInner({ workspaceId, teamId }: MembersInnerProps) {
  const qc = useQueryClient();
  const members = useQuery({
    queryKey: ['sp3-team-members', teamId],
    queryFn: () => fetchTeamMembers(workspaceId, teamId),
  });
  const [newUid, setNewUid] = useState('');

  const addMut = useMutation({
    mutationFn: (uid: number) => addTeamMember(workspaceId, teamId, uid),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-team-members', teamId] }); setNewUid(''); },
  });
  const remMut = useMutation({
    mutationFn: (uid: number) => removeTeamMember(workspaceId, teamId, uid),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-team-members', teamId] }),
  });

  return (
    <div className="mt-3 pl-4 border-l-2 border-gray-200">
      <div className="flex gap-2 mb-2">
        <input value={newUid} onChange={(e) => setNewUid(e.target.value)} type="number"
          placeholder="User ID" className="border rounded px-2 py-1 w-32 text-sm" />
        <button onClick={() => { const n = Number(newUid); if (n > 0) addMut.mutate(n); }}
          className="px-2 py-1 bg-blue-600 text-white rounded text-xs">+ Anggota</button>
      </div>
      {(members.data ?? []).map((m) => (
        <div key={m.user_id} className="flex justify-between text-sm py-1">
          <span>User #{m.user_id}</span>
          <button onClick={() => remMut.mutate(m.user_id)}
            className="text-red-600 hover:underline text-xs">Hapus</button>
        </div>
      ))}
    </div>
  );
}
