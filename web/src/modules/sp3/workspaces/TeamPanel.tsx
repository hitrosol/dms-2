import { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { ChevronDown, ChevronRight, Plus, Trash2, Users as UsersIcon } from 'lucide-react';
import { toast } from 'sonner';
import {
  fetchTeams, createTeam, deleteTeam,
  fetchTeamMembers, addTeamMember, removeTeamMember,
} from '@/api/sp3-team';
import { ApiError } from '@/api/types';
import { Input } from '@/ui/input';
import { Button } from '@/ui/button';
import { EmptyState } from '@/components/EmptyState';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { UserPicker } from '@/components/UserPicker';

interface Props { workspaceId: number; }

export function TeamPanel({ workspaceId }: Props) {
  const qc = useQueryClient();
  const teams = useQuery({
    queryKey: ['sp3-teams', workspaceId],
    queryFn: () => fetchTeams(workspaceId),
  });

  const [newName, setNewName] = useState('');
  const [expanded, setExpanded] = useState<number | null>(null);
  const [pendingDelete, setPendingDelete] = useState<{ id: number; name: string } | null>(null);

  const createMut = useMutation({
    mutationFn: (name: string) => createTeam(workspaceId, name),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-teams', workspaceId] }); setNewName(''); toast.success('Team dibuat'); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });
  const delMut = useMutation({
    mutationFn: (id: number) => deleteTeam(workspaceId, id),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-teams', workspaceId] }); toast.success('Team dihapus'); setPendingDelete(null); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });

  return (
    <div>
      <h2 className="text-lg font-semibold">Teams</h2>
      <p className="text-sm text-muted-foreground mt-0.5">
        Team scope per-workspace. Pakai team untuk grant role ke kelompok user sekaligus.
      </p>
      <div className="flex gap-2 mt-3 max-w-md">
        <Input
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          placeholder="Nama team baru"
        />
        <Button
          onClick={() => { if (newName.trim()) createMut.mutate(newName.trim()); }}
          disabled={createMut.isPending || !newName.trim()}
        >
          <Plus className="w-4 h-4 mr-1" /> Team
        </Button>
      </div>

      <div className="mt-4 border border-border rounded-lg overflow-hidden">
        {(teams.data ?? []).length === 0 ? (
          <EmptyState
            icon={UsersIcon}
            title="Belum ada team"
            description="Buat team pertama untuk grouping user."
          />
        ) : (
          <ul className="divide-y divide-border">
            {(teams.data ?? []).map((t) => (
              <li key={t.id}>
                <div className="flex items-center justify-between px-4 py-3 hover:bg-muted/30 transition-colors">
                  <button
                    onClick={() => setExpanded(expanded === t.id ? null : t.id)}
                    className="flex items-center gap-2 text-left flex-1 min-w-0"
                  >
                    {expanded === t.id
                      ? <ChevronDown className="w-4 h-4 text-muted-foreground shrink-0" />
                      : <ChevronRight className="w-4 h-4 text-muted-foreground shrink-0" />
                    }
                    <span className="font-medium truncate">{t.name}</span>
                  </button>
                  <Button
                    variant="ghost" size="sm"
                    onClick={() => setPendingDelete({ id: t.id, name: t.name })}
                  >
                    <Trash2 className="w-4 h-4 text-destructive" />
                  </Button>
                </div>
                {expanded === t.id && (
                  <div className="bg-muted/20 border-t border-border px-4 py-3">
                    <TeamMembersInner workspaceId={workspaceId} teamId={t.id} />
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>

      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(o) => { if (!o) setPendingDelete(null); }}
        title="Hapus team?"
        description={pendingDelete ? `Team "${pendingDelete.name}" dan semua membership-nya akan dihapus.` : ''}
        destructive
        confirmLabel="Hapus"
        loading={delMut.isPending}
        onConfirm={() => pendingDelete && delMut.mutate(pendingDelete.id)}
      />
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
  const [selectedUserId, setSelectedUserId] = useState<number | null>(null);

  const addMut = useMutation({
    mutationFn: (uid: number) => addTeamMember(workspaceId, teamId, uid),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-team-members', teamId] }); setSelectedUserId(null); toast.success('Member ditambahkan'); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });
  const remMut = useMutation({
    mutationFn: (uid: number) => removeTeamMember(workspaceId, teamId, uid),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sp3-team-members', teamId] }); toast.success('Member dihapus'); },
    onError: (err) => toast.error(err instanceof ApiError ? err.body.message : 'Gagal'),
  });

  return (
    <div className="space-y-3">
      <div className="flex gap-2 max-w-sm">
        <div className="flex-1">
          <UserPicker
            value={selectedUserId}
            onChange={setSelectedUserId}
            excludeUserIds={(members.data ?? []).map((m) => m.user_id)}
            placeholder="Pilih user..."
          />
        </div>
        <Button
          onClick={() => { if (selectedUserId) addMut.mutate(selectedUserId); }}
          disabled={addMut.isPending || !selectedUserId}
          size="sm"
        >
          + Member
        </Button>
      </div>
      {(members.data ?? []).length === 0 ? (
        <p className="text-xs text-muted-foreground italic">Belum ada member.</p>
      ) : (
        <ul className="space-y-1">
          {(members.data ?? []).map((m) => (
            <li key={m.user_id} className="flex items-center justify-between text-sm py-1">
              <span className="font-mono">User #{m.user_id}</span>
              <Button variant="ghost" size="sm" onClick={() => remMut.mutate(m.user_id)}>
                <Trash2 className="w-3.5 h-3.5 text-destructive" />
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
