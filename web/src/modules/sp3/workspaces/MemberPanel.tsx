import { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import {
  fetchMembers, addMember, removeMember,
  fetchRoleAssignments, grantRole, revokeRole,
} from '../../../api/sp3-workspace';
import { fetchTeams } from '../../../api/sp3-team';
import type { WorkspaceRole } from './types';

const ROLES: WorkspaceRole[] = ['drafter', 'reviewer', 'approver', 'admin_sp3', 'user'];

interface Props { workspaceId: number; }

export function MemberPanel({ workspaceId }: Props) {
  const qc = useQueryClient();

  const members = useQuery({
    queryKey: ['sp3-members', workspaceId],
    queryFn: () => fetchMembers(workspaceId),
  });
  const roles = useQuery({
    queryKey: ['sp3-roles', workspaceId],
    queryFn: () => fetchRoleAssignments(workspaceId),
  });
  const teams = useQuery({
    queryKey: ['sp3-teams', workspaceId],
    queryFn: () => fetchTeams(workspaceId),
  });

  const [newUserId, setNewUserId] = useState('');

  const addMut = useMutation({
    mutationFn: (uid: number) => addMember(workspaceId, uid),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-members', workspaceId] }); setNewUserId(''); },
  });
  const removeMut = useMutation({
    mutationFn: (uid: number) => removeMember(workspaceId, uid),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-members', workspaceId] }),
  });
  const grantMut = useMutation({
    mutationFn: (vars: { role: string; principalType: string; principalId: number }) =>
      grantRole(workspaceId, vars.role, vars.principalType, vars.principalId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-roles', workspaceId] }),
  });
  const revokeMut = useMutation({
    mutationFn: (id: number) => revokeRole(workspaceId, id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-roles', workspaceId] }),
  });

  return (
    <div className="space-y-6">
      {/* Members section */}
      <section>
        <h2 className="text-lg font-semibold mb-2">Anggota Workspace</h2>
        <p className="text-sm text-gray-600 mb-2">
          User harus jadi anggota workspace dulu sebelum bisa diberi role.
        </p>
        <div className="flex gap-2 mb-3">
          <input value={newUserId} onChange={(e) => setNewUserId(e.target.value)}
            type="number" placeholder="User ID"
            className="border rounded px-3 py-1 w-32" />
          <button onClick={() => { const n = Number(newUserId); if (n > 0) addMut.mutate(n); }}
            className="px-3 py-1 bg-blue-600 text-white rounded text-sm">
            Tambah Anggota
          </button>
        </div>
        <table className="w-full text-sm border">
          <thead className="bg-gray-50">
            <tr>
              <th className="text-left px-3 py-2">User ID</th>
              <th className="text-left px-3 py-2">Ditambah</th>
              <th className="px-3 py-2"></th>
            </tr>
          </thead>
          <tbody>
            {(members.data ?? []).map((m) => (
              <tr key={m.user_id} className="border-t">
                <td className="px-3 py-2">{m.user_id}</td>
                <td className="px-3 py-2 text-gray-600">{new Date(m.added_at).toLocaleString()}</td>
                <td className="px-3 py-2 text-right">
                  <button onClick={() => removeMut.mutate(m.user_id)}
                    className="text-red-600 hover:underline text-xs">Hapus</button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      {/* Role assignments */}
      <section>
        <h2 className="text-lg font-semibold mb-2">Role Assignments</h2>
        <div className="flex gap-2 mb-3 items-end flex-wrap">
          <GrantRoleForm
            roles={ROLES}
            teams={teams.data ?? []}
            members={members.data ?? []}
            onGrant={(r, pt, pid) => grantMut.mutate({ role: r, principalType: pt, principalId: pid })}
          />
        </div>
        <table className="w-full text-sm border">
          <thead className="bg-gray-50">
            <tr>
              <th className="text-left px-3 py-2">Role</th>
              <th className="text-left px-3 py-2">Tipe</th>
              <th className="text-left px-3 py-2">Principal ID</th>
              <th className="px-3 py-2"></th>
            </tr>
          </thead>
          <tbody>
            {(roles.data ?? []).map((ra) => (
              <tr key={ra.id} className="border-t">
                <td className="px-3 py-2"><span className="font-mono bg-gray-100 px-2 py-1 rounded text-xs">{ra.role}</span></td>
                <td className="px-3 py-2">{ra.principal_type}</td>
                <td className="px-3 py-2">{ra.principal_id}</td>
                <td className="px-3 py-2 text-right">
                  <button onClick={() => revokeMut.mutate(ra.id)}
                    className="text-red-600 hover:underline text-xs">Cabut</button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </div>
  );
}

interface GrantFormProps {
  roles: WorkspaceRole[];
  members: { user_id: number }[];
  teams: { id: number; name: string }[];
  onGrant: (role: string, principalType: string, principalId: number) => void;
}

function GrantRoleForm({ roles, members, teams, onGrant }: GrantFormProps) {
  const [role, setRole] = useState<WorkspaceRole>('drafter');
  const [pType, setPType] = useState<'user' | 'team'>('user');
  const [pId, setPId] = useState('');

  return (
    <>
      <select value={role} onChange={(e) => setRole(e.target.value as WorkspaceRole)}
        className="border rounded px-2 py-1">
        {roles.map((r) => <option key={r} value={r}>{r}</option>)}
      </select>
      <select value={pType} onChange={(e) => setPType(e.target.value as 'user' | 'team')}
        className="border rounded px-2 py-1">
        <option value="user">User</option>
        <option value="team">Team</option>
      </select>
      {pType === 'user' ? (
        <select value={pId} onChange={(e) => setPId(e.target.value)}
          className="border rounded px-2 py-1">
          <option value="">— pilih user —</option>
          {members.map((m) => <option key={m.user_id} value={m.user_id}>User #{m.user_id}</option>)}
        </select>
      ) : (
        <select value={pId} onChange={(e) => setPId(e.target.value)}
          className="border rounded px-2 py-1">
          <option value="">— pilih team —</option>
          {teams.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
        </select>
      )}
      <button onClick={() => { const n = Number(pId); if (n > 0) onGrant(role, pType, n); }}
        className="px-3 py-1 bg-blue-600 text-white rounded text-sm">
        Grant Role
      </button>
    </>
  );
}
