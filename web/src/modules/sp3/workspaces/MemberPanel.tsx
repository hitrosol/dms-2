import { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { Trash2, Plus, ShieldCheck } from 'lucide-react';
import {
  fetchMembers, addMember, removeMember,
  fetchRoleAssignments, grantRole, revokeRole,
} from '@/api/sp3-workspace';
import { fetchTeams } from '@/api/sp3-team';
import type { WorkspaceRole, WorkspaceMember } from './types';
import { ApiError } from '@/api/types';
import { Button } from '@/ui/button';
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/ui/select';
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from '@/ui/table';
import { RoleBadge } from '@/components/RoleBadge';
import { EmptyState } from '@/components/EmptyState';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { UserPicker } from '@/components/UserPicker';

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

  const [selectedUserId, setSelectedUserId] = useState<number | null>(null);
  const [pendingRemove, setPendingRemove] = useState<number | null>(null);
  const [pendingRevoke, setPendingRevoke] = useState<number | null>(null);

  const invalidateMembers = () =>
    qc.invalidateQueries({ queryKey: ['sp3-members', workspaceId] });
  const invalidateRoles = () =>
    qc.invalidateQueries({ queryKey: ['sp3-roles', workspaceId] });

  const addMut = useMutation({
    mutationFn: (uid: number) => addMember(workspaceId, uid),
    onSuccess: () => { invalidateMembers(); setSelectedUserId(null); toast.success('Anggota ditambahkan'); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });
  const removeMut = useMutation({
    mutationFn: (uid: number) => removeMember(workspaceId, uid),
    onSuccess: () => { invalidateMembers(); toast.success('Anggota dihapus'); setPendingRemove(null); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });
  const grantMut = useMutation({
    mutationFn: (vars: { role: string; principalType: string; principalId: number }) =>
      grantRole(workspaceId, vars.role, vars.principalType, vars.principalId),
    onSuccess: () => { invalidateRoles(); toast.success('Role diberikan'); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });
  const revokeMut = useMutation({
    mutationFn: (id: number) => revokeRole(workspaceId, id),
    onSuccess: () => { invalidateRoles(); toast.success('Role dicabut'); setPendingRevoke(null); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });

  return (
    <div className="space-y-8">
      {/* Members section */}
      <section>
        <h2 className="text-lg font-semibold">Anggota Workspace</h2>
        <p className="text-sm text-muted-foreground mt-0.5">
          User harus jadi anggota workspace dulu sebelum bisa diberi role.
        </p>
        <div className="flex gap-2 mt-3 max-w-md">
          <div className="flex-1">
            <UserPicker
              value={selectedUserId}
              onChange={setSelectedUserId}
              excludeUserIds={(members.data ?? []).map((m) => m.user_id)}
              placeholder="Pilih user untuk ditambahkan..."
            />
          </div>
          <Button
            onClick={() => { if (selectedUserId) addMut.mutate(selectedUserId); }}
            disabled={addMut.isPending || !selectedUserId}
          >
            <Plus className="w-4 h-4 mr-1" /> Anggota
          </Button>
        </div>

        <div className="mt-4 border border-border rounded-lg overflow-hidden">
          {(members.data ?? []).length === 0 ? (
            <EmptyState title="Belum ada anggota" description="Tambah user ke workspace dulu." />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Anggota</TableHead>
                  <TableHead>Ditambah</TableHead>
                  <TableHead className="w-20" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {(members.data ?? []).map((m) => (
                  <TableRow key={m.user_id}>
                    <TableCell>
                      <div className="font-medium">{m.full_name || m.username || `#${m.user_id}`}</div>
                      {m.username && (
                        <div className="text-xs text-muted-foreground font-mono">@{m.username}</div>
                      )}
                    </TableCell>
                    <TableCell className="text-muted-foreground text-sm">
                      {new Date(m.added_at).toLocaleString()}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="ghost" size="sm"
                        onClick={() => setPendingRemove(m.user_id)}
                      >
                        <Trash2 className="w-4 h-4 text-destructive" />
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </div>
      </section>

      {/* Role assignments */}
      <section>
        <h2 className="text-lg font-semibold">Role Assignments</h2>
        <p className="text-sm text-muted-foreground mt-0.5">
          Berikan role per user atau per team.
        </p>
        <div className="mt-3 flex gap-2 items-end flex-wrap">
          <GrantRoleForm
            roles={ROLES}
            teams={teams.data ?? []}
            members={members.data ?? []}
            onGrant={(r, pt, pid) => grantMut.mutate({ role: r, principalType: pt, principalId: pid })}
            pending={grantMut.isPending}
          />
        </div>

        <div className="mt-4 border border-border rounded-lg overflow-hidden">
          {(roles.data ?? []).length === 0 ? (
            <EmptyState
              icon={ShieldCheck}
              title="Belum ada role assignment"
              description="Berikan role ke anggota atau team menggunakan form di atas."
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Role</TableHead>
                  <TableHead>Tipe</TableHead>
                  <TableHead>Principal</TableHead>
                  <TableHead className="w-20" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {(roles.data ?? []).map((ra) => (
                  <TableRow key={ra.id}>
                    <TableCell><RoleBadge role={ra.role} /></TableCell>
                    <TableCell className="text-sm">{ra.principal_type === 'team' ? 'Team' : 'User'}</TableCell>
                    <TableCell className="text-sm">
                      <span className="font-medium">{ra.principal_name || `#${ra.principal_id}`}</span>
                      {ra.principal_type === 'user' && ra.principal_username && (
                        <span className="text-xs text-muted-foreground font-mono"> @{ra.principal_username}</span>
                      )}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="ghost" size="sm"
                        onClick={() => setPendingRevoke(ra.id)}
                      >
                        <Trash2 className="w-4 h-4 text-destructive" />
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </div>
      </section>

      <ConfirmDialog
        open={pendingRemove !== null}
        onOpenChange={(o) => { if (!o) setPendingRemove(null); }}
        title="Hapus anggota?"
        description={`${
          (members.data ?? []).find((m) => m.user_id === pendingRemove)?.full_name
            ?? `User #${pendingRemove}`
        } akan kehilangan akses ke workspace ini.`}
        destructive
        confirmLabel="Hapus"
        loading={removeMut.isPending}
        onConfirm={() => pendingRemove !== null && removeMut.mutate(pendingRemove)}
      />

      <ConfirmDialog
        open={pendingRevoke !== null}
        onOpenChange={(o) => { if (!o) setPendingRevoke(null); }}
        title="Cabut role?"
        description="Role assignment ini akan dihapus."
        destructive
        confirmLabel="Cabut"
        loading={revokeMut.isPending}
        onConfirm={() => pendingRevoke !== null && revokeMut.mutate(pendingRevoke)}
      />
    </div>
  );
}

interface GrantFormProps {
  roles: WorkspaceRole[];
  members: WorkspaceMember[];
  teams: { id: number; name: string }[];
  onGrant: (role: string, principalType: string, principalId: number) => void;
  pending: boolean;
}

function GrantRoleForm({ roles, members, teams, onGrant, pending }: GrantFormProps) {
  const [role, setRole] = useState<WorkspaceRole>('drafter');
  const [pType, setPType] = useState<'user' | 'team'>('user');
  const [pId, setPId] = useState('');

  const principalOptions = pType === 'user'
    ? members.map((m) => ({
        value: String(m.user_id),
        label: m.full_name || m.username
          ? `${m.full_name || m.username}${m.username ? ` (@${m.username})` : ''}`
          : `User #${m.user_id}`,
      }))
    : teams.map((t) => ({ value: String(t.id), label: t.name }));

  return (
    <>
      <div className="space-y-1.5">
        <label className="text-xs font-medium text-muted-foreground">Role</label>
        <Select value={role} onValueChange={(v) => setRole(v as WorkspaceRole)}>
          <SelectTrigger className="w-40"><SelectValue /></SelectTrigger>
          <SelectContent>
            {roles.map((r) => <SelectItem key={r} value={r}>{r}</SelectItem>)}
          </SelectContent>
        </Select>
      </div>
      <div className="space-y-1.5">
        <label className="text-xs font-medium text-muted-foreground">Untuk</label>
        <Select value={pType} onValueChange={(v) => { setPType(v as 'user' | 'team'); setPId(''); }}>
          <SelectTrigger className="w-32"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="user">User</SelectItem>
            <SelectItem value="team">Team</SelectItem>
          </SelectContent>
        </Select>
      </div>
      <div className="space-y-1.5">
        <label className="text-xs font-medium text-muted-foreground">
          {pType === 'user' ? 'Pilih user' : 'Pilih team'}
        </label>
        <Select value={pId} onValueChange={setPId}>
          <SelectTrigger className="w-48">
            <SelectValue placeholder="—" />
          </SelectTrigger>
          <SelectContent>
            {principalOptions.map((o) => (
              <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <Button
        onClick={() => { const n = Number(pId); if (n > 0) onGrant(role, pType, n); }}
        disabled={pending || !pId}
      >
        Grant Role
      </Button>
    </>
  );
}
