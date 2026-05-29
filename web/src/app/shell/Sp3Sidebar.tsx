import { Fragment, useEffect, useMemo, useState } from 'react';
import { useNavigate, useParams, Link } from 'react-router-dom';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import {
  ChevronDown, ChevronRight, Star, MoreHorizontal, Plus,
  Settings as SettingsIcon, Edit as EditIcon, Trash2,
  Star as StarIcon, FileText, ScrollText, BarChart3, Upload,
} from 'lucide-react';
import { toast } from 'sonner';
import { useAuth } from '../auth/AuthContext';
import {
  loadSidebarState, saveSidebarState,
  type PersistedSidebarState,
} from '@/modules/sp3/state/sidebarState';
import { fetchWorkspaces, deleteWorkspace } from '@/api/sp3-workspace';
import { favoriteWorkspace, unfavoriteWorkspace, unfavoriteDocument } from '@/api/sp3-favorite';
import { fetchFavoriteDocuments } from '@/api/sp3-document';
import { ApiError } from '@/api/types';
import type { Workspace } from '@/modules/sp3/workspaces/types';
import type { Document } from '@/modules/sp3/documents/types';
import { Button } from '@/ui/button';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem,
  DropdownMenuSeparator, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';
import { cn } from '@/lib/utils';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { UserMenu } from './UserMenu';
import { WorkspaceDocTree } from '@/modules/sp3/workspaces/WorkspaceDocTree';

// Section order shown in the sidebar — favorites first, then collaborative
// workspaces I created, then ones I'm a member of but didn't create, then
// my private (single-member) workspaces last.
const SECTION_ORDER = ['favorites', 'workspace', 'shared', 'private'] as const;
type SectionKey = (typeof SECTION_ORDER)[number];

const SECTION_LABELS: Record<SectionKey, string> = {
  favorites: 'FAVORITES',
  workspace: 'WORKSPACE',
  shared: 'SHARED',
  private: 'PRIVATE',
};

function bucketize(workspaces: Workspace[], userId: number | undefined) {
  const favorites: Workspace[] = [];
  const workspace: Workspace[] = [];
  const shared: Workspace[] = [];
  const privateWs: Workspace[] = [];
  for (const w of workspaces) {
    const isMine = userId != null && w.created_by === userId;
    if (isMine) {
      // I created this workspace. If it's just me, it's PRIVATE; otherwise
      // it's a collaborative WORKSPACE.
      if (w.member_count > 1) {
        workspace.push(w);
      } else {
        privateWs.push(w);
      }
    } else {
      // Created by someone else and I'm a member.
      shared.push(w);
    }
    if (w.is_favorite) favorites.push(w);
  }
  return { favorites, workspace, shared, private: privateWs };
}

export function Sp3Sidebar() {
  const { user } = useAuth();
  const qc = useQueryClient();
  const params = useParams();
  const activeWorkspaceId = params.id ? Number(params.id) : null;
  const activeDocId = params.docId ? Number(params.docId) : null;

  const [state, setState] = useState<PersistedSidebarState>(() => loadSidebarState());
  const [pendingDelete, setPendingDelete] = useState<{ id: number; name: string } | null>(null);

  // Auto-expand the active workspace in URL
  useEffect(() => {
    if (activeWorkspaceId != null && !state.expandedWorkspaceIds.includes(activeWorkspaceId)) {
      setState((s) => ({
        ...s,
        expandedWorkspaceIds: [...s.expandedWorkspaceIds, activeWorkspaceId],
      }));
    }
  }, [activeWorkspaceId, state.expandedWorkspaceIds]);

  // Debounced save to localStorage
  useEffect(() => {
    const t = setTimeout(() => saveSidebarState(state), 200);
    return () => clearTimeout(t);
  }, [state]);

  const workspacesQuery = useQuery({
    queryKey: ['sp3-workspaces'],
    queryFn: fetchWorkspaces,
  });

  const favoriteMut = useMutation({
    mutationFn: async (ws: Workspace) => {
      if (ws.is_favorite) {
        await unfavoriteWorkspace(ws.id);
      } else {
        await favoriteWorkspace(ws.id);
      }
    },
    onMutate: async (ws) => {
      await qc.cancelQueries({ queryKey: ['sp3-workspaces'] });
      const prev = qc.getQueryData<Workspace[]>(['sp3-workspaces']);
      if (prev) {
        qc.setQueryData<Workspace[]>(
          ['sp3-workspaces'],
          prev.map((w) => (w.id === ws.id ? { ...w, is_favorite: !w.is_favorite } : w)),
        );
      }
      return { prev };
    },
    onError: (_err, _ws, ctx) => {
      if (ctx?.prev) qc.setQueryData(['sp3-workspaces'], ctx.prev);
      toast.error('Gagal toggle favorite');
    },
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ['sp3-workspaces'] });
    },
  });

  const favDocsQuery = useQuery({
    queryKey: ['sp3-favorite-documents'],
    queryFn: fetchFavoriteDocuments,
  });

  const docUnfavoriteMut = useMutation({
    mutationFn: (docId: number) => unfavoriteDocument(docId),
    onMutate: async (docId) => {
      await qc.cancelQueries({ queryKey: ['sp3-favorite-documents'] });
      const prev = qc.getQueryData<Document[]>(['sp3-favorite-documents']);
      qc.setQueryData<Document[]>(['sp3-favorite-documents'], (old) =>
        (old ?? []).filter((d) => d.id !== docId),
      );
      return { prev };
    },
    onError: (_e, _id, ctx) => {
      if (ctx?.prev) qc.setQueryData(['sp3-favorite-documents'], ctx.prev);
      toast.error('Gagal menghapus favorit');
    },
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ['sp3-favorite-documents'] });
      // The doc's row in its workspace tree should reflect the new star state.
      qc.invalidateQueries({ predicate: (q) => q.queryKey[0] === 'sp3-documents' });
    },
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => deleteWorkspace(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sp3-workspaces'] });
      toast.success('Workspace dihapus');
      setPendingDelete(null);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menghapus';
      toast.error(msg);
    },
  });

  const toggleSection = (key: SectionKey) => {
    setState((s) => ({ ...s, sections: { ...s.sections, [key]: !s.sections[key] } }));
  };

  const toggleWorkspaceExpand = (id: number) => {
    setState((s) => ({
      ...s,
      expandedWorkspaceIds: s.expandedWorkspaceIds.includes(id)
        ? s.expandedWorkspaceIds.filter((x) => x !== id)
        : [...s.expandedWorkspaceIds, id],
    }));
  };

  const buckets = useMemo(
    () => bucketize(workspacesQuery.data ?? [], user?.id),
    [workspacesQuery.data, user?.id],
  );

  return (
    <aside className="w-full h-full bg-card border-r border-border flex flex-col">
      <div className="px-4 py-3 border-b border-border">
        <div className="text-sm font-semibold text-foreground">Panduan Perusahaan</div>
      </div>

      <div className="flex-1 overflow-y-auto py-2">
        {workspacesQuery.isLoading && (
          <div className="px-4 py-2 text-xs text-muted-foreground italic">Memuat...</div>
        )}
        {workspacesQuery.isError && (
          <div className="px-4 py-2 text-xs text-destructive">Gagal memuat workspaces</div>
        )}

        {SECTION_ORDER.map((key) => (
          <Fragment key={key}>
            <Section
              label={SECTION_LABELS[key]}
              expanded={state.sections[key]}
              onToggle={() => toggleSection(key)}
              withStar={key === 'favorites'}
            >
              {(() => {
                const favDocs = key === 'favorites' ? (favDocsQuery.data ?? []) : [];
                const isEmpty = buckets[key].length === 0 && favDocs.length === 0;
                if (isEmpty) {
                  return (
                    <div className="px-6 py-1 text-xs text-muted-foreground italic">
                      {key === 'favorites' ? 'Belum ada favorit' : 'Belum ada workspace'}
                    </div>
                  );
                }
                return (
                  <>
                    {buckets[key].map((w) => (
                      <WorkspaceRow
                        key={`${key}-${w.id}`}
                        ws={w}
                        active={activeWorkspaceId === w.id}
                        expanded={state.expandedWorkspaceIds.includes(w.id)}
                        onToggleExpand={() => toggleWorkspaceExpand(w.id)}
                        onToggleFavorite={() => favoriteMut.mutate(w)}
                        onAskDelete={() => setPendingDelete({ id: w.id, name: w.name })}
                      />
                    ))}
                    {favDocs.map((d) => (
                      <FavoriteDocRow
                        key={`favdoc-${d.id}`}
                        doc={d}
                        active={activeDocId === d.id}
                        onUnfavorite={() => docUnfavoriteMut.mutate(d.id)}
                      />
                    ))}
                  </>
                );
              })()}
            </Section>
            {key === 'favorites' && (
              <TemplateNavLink
                activeWorkspaceId={activeWorkspaceId}
                fallbackWorkspaceId={
                  workspacesQuery.data && workspacesQuery.data.length > 0
                    ? workspacesQuery.data[0].id
                    : null
                }
              />
            )}
          </Fragment>
        ))}

        <div className="px-4 mt-2">
          <Button asChild variant="ghost" size="sm" className="w-full justify-start">
            <Link to="/sp3/analytics">
              <BarChart3 className="w-4 h-4 mr-2" /> Analytics Global
            </Link>
          </Button>
        </div>

        <div className="px-4 mt-2">
          <Button asChild variant="ghost" size="sm" className="w-full justify-start">
            <Link to="/sp3/audit">
              <ScrollText className="w-4 h-4 mr-2" /> Audit Global
            </Link>
          </Button>
        </div>

        <div className="px-4 mt-4">
          <Button asChild variant="outline" size="sm" className="w-full justify-start">
            <Link to="/sp3/workspaces/new">
              <Plus className="w-4 h-4 mr-2" /> Workspace baru
            </Link>
          </Button>
        </div>
      </div>

      <UserMenu />

      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(o) => { if (!o) setPendingDelete(null); }}
        title="Hapus workspace?"
        description={pendingDelete ? `Workspace "${pendingDelete.name}" dan semua data terkait akan dihapus.` : ''}
        destructive
        confirmLabel="Hapus"
        loading={deleteMut.isPending}
        onConfirm={() => pendingDelete && deleteMut.mutate(pendingDelete.id)}
      />
    </aside>
  );
}

// ── Favorited document row (shown inside the FAVORITES section) ───────────

function FavoriteDocRow({
  doc,
  active,
  onUnfavorite,
}: {
  doc: Document;
  active: boolean;
  onUnfavorite: () => void;
}) {
  return (
    <Link
      to={`/sp3/workspaces/${doc.workspace_id}/doc/${doc.id}`}
      className={cn(
        'flex items-center gap-2 pl-6 pr-3 py-1 text-xs transition-colors',
        active ? 'bg-accent text-accent-foreground font-medium' : 'text-muted-foreground hover:bg-muted/50',
      )}
      title={doc.document_number ? `${doc.document_number} — ${doc.title}` : doc.title}
    >
      <FileText className="w-3.5 h-3.5 shrink-0" />
      <span className="truncate flex-1">{doc.title}</span>
      <button
        type="button"
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          onUnfavorite();
        }}
        className="shrink-0 p-0.5 rounded hover:bg-muted"
        aria-label="Hapus dari favorit"
        title="Hapus dari favorit"
      >
        <Star className="w-3.5 h-3.5 fill-warning text-warning" />
      </button>
    </Link>
  );
}

// ── Template nav link ───────────────────────────────────────────────────

function TemplateNavLink({
  activeWorkspaceId,
  fallbackWorkspaceId,
}: {
  activeWorkspaceId: number | null;
  fallbackWorkspaceId: number | null;
}) {
  const wsId = activeWorkspaceId ?? fallbackWorkspaceId;
  if (wsId == null) return null;
  return (
    <div className="mb-2 px-2">
      <Link
        to={`/sp3/workspaces/${wsId}/templates`}
        className="flex items-center gap-2 px-2 py-1.5 text-xs uppercase tracking-wider text-muted-foreground font-semibold hover:text-foreground hover:bg-muted/50 rounded transition-colors"
      >
        <FileText className="w-3 h-3" />
        <span>TEMPLATE</span>
      </Link>
    </div>
  );
}

// ── Section component ───────────────────────────────────────────────────

interface SectionProps {
  label: string;
  expanded: boolean;
  withStar?: boolean;
  onToggle: () => void;
  children: React.ReactNode;
}

function Section({ label, expanded, withStar, onToggle, children }: SectionProps) {
  return (
    <div className="mb-2">
      <button
        onClick={onToggle}
        className="w-full flex items-center gap-1 px-4 py-1 text-xs uppercase tracking-wider text-muted-foreground font-semibold hover:text-foreground"
      >
        {expanded ? <ChevronDown className="w-3 h-3" /> : <ChevronRight className="w-3 h-3" />}
        {withStar && <StarIcon className="w-3 h-3 fill-warning text-warning" />}
        <span>{label}</span>
      </button>
      {expanded && <div className="mt-0.5">{children}</div>}
    </div>
  );
}

// ── Workspace row component ─────────────────────────────────────────────

interface WorkspaceRowProps {
  ws: Workspace;
  active: boolean;
  expanded: boolean;
  onToggleExpand: () => void;
  onToggleFavorite: () => void;
  onAskDelete: () => void;
}

function WorkspaceRow({
  ws, active, expanded,
  onToggleExpand, onToggleFavorite, onAskDelete,
}: WorkspaceRowProps) {
  const nav = useNavigate();
  const initials = ws.name.slice(0, 2).toUpperCase();

  return (
    <>
      <div
        className={cn(
          'group flex items-center gap-1 px-3 py-1 hover:bg-muted/50 transition-colors',
          active && 'bg-accent text-accent-foreground',
        )}
      >
        <button
          onClick={onToggleExpand}
          className="w-4 h-4 flex items-center justify-center shrink-0"
          aria-label={expanded ? 'Collapse' : 'Expand'}
        >
          {expanded ? <ChevronDown className="w-3 h-3" /> : <ChevronRight className="w-3 h-3" />}
        </button>
        <div className="w-5 h-5 rounded bg-accent text-accent-foreground flex items-center justify-center text-[10px] font-semibold shrink-0">
          {initials}
        </div>
        <Link
          to={`/sp3/workspaces/${ws.id}`}
          className={cn('flex-1 truncate text-sm', active && 'font-medium')}
        >
          {ws.name}
        </Link>
        <button
          onClick={onToggleFavorite}
          className="opacity-0 group-hover:opacity-100 transition-opacity shrink-0 p-0.5"
          aria-label={ws.is_favorite ? 'Hapus dari favorit' : 'Tambah ke favorit'}
        >
          <Star
            className={cn(
              'w-3.5 h-3.5',
              ws.is_favorite ? 'fill-warning text-warning opacity-100' : 'text-muted-foreground',
            )}
          />
        </button>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              className="opacity-0 group-hover:opacity-100 transition-opacity shrink-0 p-0.5"
              aria-label="Workspace actions"
            >
              <MoreHorizontal className="w-3.5 h-3.5 text-muted-foreground" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-48">
            <DropdownMenuItem onClick={() => nav(`/sp3/workspaces/${ws.id}/settings`)}>
              <SettingsIcon className="w-4 h-4 mr-2" /> Settings
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => nav(`/sp3/workspaces/${ws.id}/settings`)}>
              <EditIcon className="w-4 h-4 mr-2" /> Rename
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => nav(`/sp3/workspaces/${ws.id}?import=1`)}>
              <Upload className="w-4 h-4 mr-2" /> Import PDF
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => nav(`/sp3/workspaces/${ws.id}/audit`)}>
              <ScrollText className="w-4 h-4 mr-2" /> Audit
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => nav(`/sp3/workspaces/${ws.id}/analytics`)}>
              <BarChart3 className="w-4 h-4 mr-2" /> Analytics
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onClick={onAskDelete}
              className="text-destructive focus:text-destructive"
            >
              <Trash2 className="w-4 h-4 mr-2" /> Hapus
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      {expanded && (
        <div className="pl-9 py-0.5">
          <WorkspaceDocTree workspaceId={ws.id} />
        </div>
      )}
    </>
  );
}
