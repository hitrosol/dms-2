import { useEffect, useMemo, useRef, useState, type MouseEvent } from 'react';
import { Button } from '@/ui/button';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from '@/ui/sheet';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { listSnapshots, renameSnapshot, restoreSnapshot, exportSnapshotPdf } from '@/api/sp3-document';
import { toast } from 'sonner';
import { History, MoreVertical, FileDown } from 'lucide-react';
import {
  DropdownMenu, DropdownMenuCheckboxItem, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';
import { ChevronDown } from 'lucide-react';
import { cn } from '@/lib/utils';
import { SnapshotPreview } from './SnapshotPreview';
import { SnapshotApprovedDiff } from './SnapshotApprovedDiff';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/ui/tabs';
import type { SnapshotSummary } from '../types';
import { WorkflowStatusBadge } from '../workflow/WorkflowStatusBadge';
import type { DocumentStatus } from '../workflow/types';
import { Checkbox } from '@/ui/checkbox';

interface Props {
  docId: number;
  canWrite: boolean;
}

const dateTimeFmt = new Intl.DateTimeFormat('id-ID', {
  day: '2-digit', month: 'short', year: 'numeric',
  hour: '2-digit', minute: '2-digit', second: '2-digit',
});

function formatTimestamp(iso: string): string {
  return dateTimeFmt.format(new Date(iso));
}

// Mirrors backend service.go pickColor — keeps the legend dot in sync with
// each user's diff highlight tint and live cursor color.
const USER_COLOR_PALETTE = [
  '#7c3aed', '#0ea5e9', '#22c55e', '#f59e0b', '#ef4444',
  '#ec4899', '#14b8a6', '#8b5cf6', '#f97316', '#06b6d4',
];
function userColor(userId: number): string {
  return USER_COLOR_PALETTE[Math.abs(userId) % USER_COLOR_PALETTE.length];
}

function ContributorChips({ list, max = 3 }: { list: SnapshotSummary['contributors']; max?: number }) {
  if (!list || list.length === 0) return null;
  const shown = list.slice(0, max);
  const extra = list.length - shown.length;
  return (
    <span className="inline-flex flex-wrap items-center gap-x-2 gap-y-0.5">
      {shown.map((c, i) => (
        <span key={c.user_id} className="inline-flex items-center gap-1">
          <span
            aria-hidden
            className="inline-block h-2 w-2 rounded-full shrink-0"
            style={{ backgroundColor: userColor(c.user_id) }}
          />
          <span>{c.username}{i < shown.length - 1 || extra > 0 ? ',' : ''}</span>
        </span>
      ))}
      {extra > 0 && <span>+{extra}</span>}
    </span>
  );
}

export function SnapshotMenu({ docId, canWrite }: Props) {
  const qc = useQueryClient();
  const [historyOpen, setHistoryOpen] = useState(false);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editValue, setEditValue] = useState('');
  const [filter, setFilter] = useState<'all' | 'milestone' | 'approved'>('all');
  const [showHighlights, setShowHighlights] = useState(true);
  const editRef = useRef<HTMLInputElement | null>(null);

  const list = useQuery({
    queryKey: ['sp3-snapshots', docId],
    queryFn: () => listSnapshots(docId),
    enabled: historyOpen,
  });

  const visibleList = useMemo(() => {
    if (!list.data) return [];
    if (filter === 'milestone') return list.data.filter((s) => s.kind === 'transition');
    if (filter === 'approved') {
      return list.data.filter(
        (s) => s.kind === 'transition' && s.workflow_status === 'approved',
      );
    }
    return list.data;
  }, [list.data, filter]);

  useEffect(() => {
    if (!historyOpen) {
      setSelectedId(null);
      setEditingId(null);
      return;
    }
    // Auto-select first row in the visible list; also re-pick when the user
    // toggles the workflow filter and the previously selected row is hidden.
    if (visibleList.length === 0) return;
    if (selectedId == null || !visibleList.some((s) => s.id === selectedId)) {
      setSelectedId(visibleList[0].id);
    }
  }, [historyOpen, visibleList, selectedId]);

  // Focus + select all when entering edit mode.
  useEffect(() => {
    if (editingId != null) {
      const el = editRef.current;
      if (el) { el.focus(); el.select(); }
    }
  }, [editingId]);

  const rename = useMutation({
    mutationFn: ({ snapshotId, label }: { snapshotId: number; label: string | null }) =>
      renameSnapshot(docId, snapshotId, label),
    onSuccess: () => {
      setEditingId(null);
      setEditValue('');
      qc.invalidateQueries({ queryKey: ['sp3-snapshots', docId] });
    },
  });

  const restore = useMutation({
    mutationFn: (sid: number) => restoreSnapshot(docId, sid),
    onSuccess: (marker) => {
      setHistoryOpen(false);
      qc.invalidateQueries({ queryKey: ['sp3-snapshots', docId] });
      window.dispatchEvent(new CustomEvent('collab:restore', {
        detail: { docId, contentJson: marker.content_json },
      }));
    },
  });

  const selected = useMemo(
    () => list.data?.find((s) => s.id === selectedId) ?? null,
    [list.data, selectedId],
  );

  const startEdit = (target: SnapshotSummary) => {
    setSelectedId(target.id);
    setEditingId(target.id);
    setEditValue(target.label ?? '');
  };

  async function handleExportSnapshot(snapshotId: number) {
    try {
      await exportSnapshotPdf(docId, snapshotId);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Gagal membuat PDF, coba lagi');
    }
  }

  const commitEdit = (snapshotId: number) => {
    const v = editValue.trim();
    if (!v) {
      setEditingId(null);
      return;
    }
    rename.mutate({ snapshotId, label: v });
  };

  // Stop the kebab trigger/items from also triggering the row's onClick.
  const stop = (e: MouseEvent) => e.stopPropagation();

  return (
    <Sheet open={historyOpen} onOpenChange={setHistoryOpen}>
      <SheetTrigger asChild>
        <Button variant="ghost" size="icon" title="Riwayat versi" aria-label="Riwayat versi">
          <History className="h-4 w-4" />
        </Button>
      </SheetTrigger>
      <SheetContent className="w-full sm:max-w-none p-0 flex flex-col">
        <SheetHeader className="px-6 py-4 border-b">
          <div className="flex items-start justify-between gap-4">
            <div className="min-w-0">
              <SheetTitle className="leading-tight">Riwayat Versi</SheetTitle>
              <SheetDescription className="leading-tight">
                Versi otomatis tersimpan setelah 5 menit tanpa perubahan. Pilih versi di kanan untuk pratinjau, atau klik titik tiga untuk memberi nama dan memulihkan.
              </SheetDescription>
            </div>
            <div className="flex items-center gap-3 shrink-0 mr-8">
              <label className="inline-flex items-center gap-1.5 text-xs text-muted-foreground cursor-pointer select-none">
                <Checkbox
                  checked={showHighlights}
                  onCheckedChange={(v) => setShowHighlights(v === true)}
                  aria-label="Tampilkan highlight perubahan"
                />
                <span>Highlight perubahan</span>
              </label>
              <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="outline"
                  size="sm"
                  title="Filter versi"
                >
                  {filter === 'all' ? 'All' : filter === 'milestone' ? 'Milestone' : 'Approved'}
                  <ChevronDown className="ml-1 h-3.5 w-3.5" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuCheckboxItem
                  checked={filter === 'all'}
                  onSelect={(e) => { e.preventDefault(); setFilter('all'); }}
                >
                  All
                </DropdownMenuCheckboxItem>
                <DropdownMenuCheckboxItem
                  checked={filter === 'milestone'}
                  onSelect={(e) => { e.preventDefault(); setFilter('milestone'); }}
                >
                  Milestone
                </DropdownMenuCheckboxItem>
                <DropdownMenuCheckboxItem
                  checked={filter === 'approved'}
                  onSelect={(e) => { e.preventDefault(); setFilter('approved'); }}
                >
                  Approved
                </DropdownMenuCheckboxItem>
              </DropdownMenuContent>
            </DropdownMenu>
            </div>
          </div>
        </SheetHeader>

        <div className="flex-1 flex min-h-0">
          {/* LEFT — preview */}
          <div className="flex-1 overflow-auto px-6 py-5">
            {list.isLoading && (
              <div className="text-sm text-muted-foreground">Memuat daftar versi…</div>
            )}
            {!list.isLoading && visibleList.length === 0 && (
              <div className="text-sm text-muted-foreground text-center py-12">
                {filter === 'milestone'
                  ? 'Belum ada milestone workflow. Setelah transisi status (Kirim ke Review, Setujui, dst), versi-nya akan muncul di sini.'
                  : filter === 'approved'
                    ? 'Belum ada versi yang Approved.'
                    : 'Belum ada versi. Edit dokumen, lalu tunggu hingga versi otomatis tersimpan.'}
              </div>
            )}
            {selected && (
              <div className="space-y-4">
                <div>
                  <div className="flex items-center gap-2 flex-wrap">
                    {selected.label ? (
                      <h2 className="text-lg font-semibold truncate">{selected.label}</h2>
                    ) : (
                      <h2 className="text-lg font-semibold">{formatTimestamp(selected.taken_at)}</h2>
                    )}
                    {selected.kind === 'transition' && (
                      <WorkflowStatusBadge status={selected.workflow_status as DocumentStatus} />
                    )}
                  </div>
                  {selected.label && (
                    <div className="text-xs text-muted-foreground mt-1">
                      {formatTimestamp(selected.taken_at)}
                    </div>
                  )}
                  {selected.kind === 'transition' && selected.taken_by_username && (
                    <div className="text-xs text-muted-foreground mt-1">
                      Transisi oleh <strong className="text-foreground">{selected.taken_by_username}</strong>
                    </div>
                  )}
                  {selected.kind === 'transition' && selected.transition_note && (
                    <div className="mt-2 text-xs text-amber-900 bg-amber-50 border border-amber-200 rounded p-2 whitespace-pre-wrap">
                      <span className="font-medium">Catatan:</span> {selected.transition_note}
                    </div>
                  )}
                  {selected.contributors.length > 0 && (
                    <div className="text-xs text-muted-foreground mt-1 inline-flex items-center gap-1 flex-wrap">
                      <span>Diubah oleh</span>
                      <ContributorChips list={selected.contributors} max={6} />
                    </div>
                  )}
                </div>
                <div className={cn('border-t pt-4', !showHighlights && 'sp3-no-diff-highlight')}>
                  {selected.kind === 'transition' && selected.workflow_status === 'approved' ? (
                    <Tabs defaultValue="preview" className="w-full">
                      <TabsList>
                        <TabsTrigger value="preview">Pratinjau</TabsTrigger>
                        <TabsTrigger value="diff">Perubahan</TabsTrigger>
                      </TabsList>
                      <TabsContent value="preview" className="mt-4">
                        <SnapshotPreview docId={docId} snapshotId={selected.id} />
                      </TabsContent>
                      <TabsContent value="diff" className="mt-4">
                        <SnapshotApprovedDiff docId={docId} snapshotId={selected.id} />
                      </TabsContent>
                    </Tabs>
                  ) : (
                    <SnapshotPreview docId={docId} snapshotId={selected.id} />
                  )}
                </div>
              </div>
            )}
          </div>

          {/* RIGHT — list */}
          <aside className="w-80 shrink-0 border-l overflow-auto">
            <div className="p-2 space-y-1">
              {visibleList.map((s) => {
                const labeled = !!s.label;
                const isEditing = editingId === s.id;
                const isTransition = s.kind === 'transition';
                return (
                  <div
                    key={s.id}
                    onClick={() => !isEditing && setSelectedId(s.id)}
                    className={cn(
                      'group relative w-full text-left px-3 py-2 rounded-md transition-colors',
                      isEditing ? 'bg-accent' : 'cursor-pointer hover:bg-accent',
                      !isEditing && selectedId === s.id && 'bg-accent',
                    )}
                  >
                    <div className="pr-7 min-w-0">
                      {isEditing ? (
                        <input
                          ref={editRef}
                          value={editValue}
                          onChange={(e) => setEditValue(e.target.value)}
                          onClick={stop}
                          onKeyDown={(e) => {
                            if (e.key === 'Enter') { e.preventDefault(); commitEdit(s.id); }
                            else if (e.key === 'Escape') { e.preventDefault(); setEditingId(null); }
                          }}
                          onBlur={() => commitEdit(s.id)}
                          placeholder="Nama versi"
                          disabled={rename.isPending}
                          className="w-full bg-transparent border-0 outline-none p-0 text-sm font-medium placeholder:text-muted-foreground/60"
                        />
                      ) : labeled ? (
                        <div className="text-sm font-medium truncate">{s.label}</div>
                      ) : (
                        <div className="text-sm font-medium">{formatTimestamp(s.taken_at)}</div>
                      )}
                      {(isEditing || labeled) && (
                        <div className="text-xs text-muted-foreground mt-0.5">
                          {formatTimestamp(s.taken_at)}
                        </div>
                      )}
                      {isTransition && (
                        <div className="mt-1 flex items-center gap-1.5 flex-wrap">
                          <WorkflowStatusBadge status={s.workflow_status as DocumentStatus} size="sm" />
                          {s.taken_by_username && (
                            <span className="text-xs text-muted-foreground truncate">oleh {s.taken_by_username}</span>
                          )}
                        </div>
                      )}
                      {!isTransition && s.contributors.length > 0 && (
                        <div className="text-xs text-muted-foreground mt-0.5 overflow-hidden">
                          <ContributorChips list={s.contributors} />
                        </div>
                      )}
                    </div>
                    {!isEditing && (
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild onClick={stop}>
                          <Button
                            variant="ghost"
                            size="icon"
                            className="absolute right-1 top-1.5 h-6 w-6 opacity-0 group-hover:opacity-100 data-[state=open]:opacity-100"
                            aria-label="Aksi versi"
                            onClick={stop}
                          >
                            <MoreVertical className="h-3.5 w-3.5" />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" onClick={stop}>
                          <DropdownMenuItem onSelect={() => handleExportSnapshot(s.id)}>
                            <FileDown className="h-3.5 w-3.5 mr-2" /> Export PDF
                          </DropdownMenuItem>
                          {canWrite && !labeled && (
                            <DropdownMenuItem onSelect={() => startEdit(s)}>
                              Name this version
                            </DropdownMenuItem>
                          )}
                          {canWrite && labeled && (
                            <DropdownMenuItem onSelect={() => startEdit(s)}>
                              Rename
                            </DropdownMenuItem>
                          )}
                          {canWrite && labeled && (
                            <DropdownMenuItem
                              onSelect={() => rename.mutate({ snapshotId: s.id, label: null })}
                            >
                              Remove name
                            </DropdownMenuItem>
                          )}
                          {canWrite && (
                            <DropdownMenuItem onSelect={() => restore.mutate(s.id)}>
                              Restore this version
                            </DropdownMenuItem>
                          )}
                        </DropdownMenuContent>
                      </DropdownMenu>
                    )}
                  </div>
                );
              })}
            </div>
          </aside>
        </div>
      </SheetContent>
    </Sheet>
  );
}
