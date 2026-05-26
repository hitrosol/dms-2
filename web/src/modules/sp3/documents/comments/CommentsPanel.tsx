import { useState } from 'react';
import { useQuery, useMutation, useQueryClient, type UseMutationResult } from '@tanstack/react-query';
import { Button } from '@/ui/button';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';
import { Popover, PopoverContent, PopoverTrigger } from '@/ui/popover';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { listComments, createComment, updateComment, deleteComment, toggleReaction } from '@/api/sp3-comment';
import type { Comment, JsonDoc } from './types';
import { ALLOWED_EMOJIS } from './types';
import { X, Check, Undo2, MoreVertical, Pencil, Trash2, SmilePlus } from 'lucide-react';
import { cn } from '@/lib/utils';

const dateTimeFmt = new Intl.DateTimeFormat('id-ID', {
  day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit',
});
const ts = (iso: string) => dateTimeFmt.format(new Date(iso));

const PALETTE = ['#7c3aed','#0ea5e9','#22c55e','#f59e0b','#ef4444','#ec4899','#14b8a6','#8b5cf6','#f97316','#06b6d4'];
const userColor = (id: number) => PALETTE[Math.abs(id) % PALETTE.length];

interface Props {
  open: boolean;
  onClose: () => void;
  docId: number;
  currentUserId: number;
  canWrite: boolean;
  // Editor-aware callbacks injected by parent so we can scroll to a mark.
  onSelectAnchor?: (anchorId: string) => void;
  isAnchorAlive?: (anchorId: string) => boolean;
}

// CommentsPanel is a DOCKED side panel — caller mounts it as a flex sibling
// to the editor so the document stays visible. The panel only renders when
// `open` is true; the caller controls width via its layout container.
export function CommentsPanel({ open, onClose, docId, currentUserId, canWrite, onSelectAnchor, isAnchorAlive }: Props) {
  const qc = useQueryClient();
  const list = useQuery({
    queryKey: ['sp3-comments', docId],
    queryFn: () => listComments(docId),
    enabled: open,
  });

  const post = useMutation({
    mutationFn: (input: { parent_id: number; body_json: import('./types').JsonDoc }) => createComment(docId, input),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setBody = useMutation({
    mutationFn: ({ cid, body_json }: { cid: number; body_json: import('./types').JsonDoc }) => updateComment(cid, { body_json }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setResolved = useMutation({
    mutationFn: ({ cid, resolved }: { cid: number; resolved: boolean }) => updateComment(cid, { resolved }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const del = useMutation({
    mutationFn: (cid: number) => deleteComment(cid),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const react = useMutation({
    mutationFn: ({ cid, emoji }: { cid: number; emoji: string }) => toggleReaction(cid, emoji),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });

  if (!open) return null;

  const tops = list.data ?? [];
  const active = tops.filter((c) => !c.resolved_at && !c.deleted_at);
  const resolved = tops.filter((c) => c.resolved_at && !c.deleted_at);

  return (
    <aside className="h-full flex flex-col bg-background border-l">
      <header className="px-4 py-3 border-b flex items-start justify-between gap-2">
        <div className="min-w-0">
          <h2 className="text-base font-semibold leading-tight">Komentar</h2>
          <p className="text-xs text-muted-foreground leading-tight mt-0.5">
            {active.length} aktif{resolved.length ? ` • ${resolved.length} terselesaikan` : ''}
          </p>
        </div>
        <Button variant="ghost" size="icon" onClick={onClose} aria-label="Tutup panel komentar" className="h-7 w-7 shrink-0">
          <X className="h-4 w-4" />
        </Button>
      </header>

      <div className="flex-1 overflow-auto px-3 py-3 space-y-3">
        {list.isLoading && <div className="text-sm text-muted-foreground">Memuat…</div>}
        {!list.isLoading && tops.length === 0 && (
          <div className="text-sm text-muted-foreground text-center py-8">
            Belum ada komentar. Pilih teks di editor untuk menambah.
          </div>
        )}
        {active.map((c) => (
          <Thread
            key={c.id} c={c}
            currentUserId={currentUserId} canWrite={canWrite}
            onSelectAnchor={onSelectAnchor} isAnchorAlive={isAnchorAlive}
            post={post} setBody={setBody} setResolved={setResolved} del={del} react={react}
          />
        ))}
        {resolved.length > 0 && (
          <details className="pt-2">
            <summary className="text-xs uppercase tracking-wide text-muted-foreground cursor-pointer">
              Terselesaikan ({resolved.length})
            </summary>
            <div className="mt-2 space-y-3">
              {resolved.map((c) => (
                <Thread
                  key={c.id} c={c}
                  currentUserId={currentUserId} canWrite={canWrite}
                  onSelectAnchor={onSelectAnchor} isAnchorAlive={isAnchorAlive}
                  post={post} setBody={setBody} setResolved={setResolved} del={del} react={react}
                />
              ))}
            </div>
          </details>
        )}
      </div>
    </aside>
  );
}

interface ThreadProps {
  c: Comment;
  currentUserId: number;
  canWrite: boolean;
  onSelectAnchor?: (anchorId: string) => void;
  isAnchorAlive?: (anchorId: string) => boolean;
  post: UseMutationResult<Comment, Error, { parent_id: number; body_json: JsonDoc }>;
  setBody: UseMutationResult<Comment, Error, { cid: number; body_json: JsonDoc }>;
  setResolved: UseMutationResult<Comment, Error, { cid: number; resolved: boolean }>;
  del: UseMutationResult<void, Error, number>;
  react: UseMutationResult<{ added: boolean }, Error, { cid: number; emoji: string }>;
}

function Thread({ c, currentUserId, canWrite, onSelectAnchor, isAnchorAlive, post, setBody, setResolved, del, react }: ThreadProps) {
  const [reply, setReply] = useState('');
  const orphan = c.anchor_id != null && isAnchorAlive ? !isAnchorAlive(c.anchor_id) : false;

  const submitReply = () => {
    const v = reply.trim();
    if (!v) return;
    const body_json: JsonDoc = {
      type: 'doc',
      content: [{ type: 'paragraph', content: [{ type: 'text', text: v }] }],
    };
    post.mutate({ parent_id: c.id, body_json });
    setReply('');
  };

  // Top-level resolve toggle lives in the thread header (header == the top
  // CommentRow). Pass it down via an extra prop to the CommentRow when this
  // row is the thread root.
  const resolveAction = canWrite ? (
    !c.resolved_at ? (
      <Button
        size="sm" variant="ghost"
        onClick={() => setResolved.mutate({ cid: c.id, resolved: true })}
        title="Tandai selesai"
        className="h-7 w-7 p-0"
      >
        <Check className="h-4 w-4" />
      </Button>
    ) : (
      <Button
        size="sm" variant="ghost"
        onClick={() => setResolved.mutate({ cid: c.id, resolved: false })}
        title="Buka kembali"
        className="h-7 w-7 p-0"
      >
        <Undo2 className="h-4 w-4" />
      </Button>
    )
  ) : null;

  return (
    <div
      className={cn(
        'rounded-md border p-3 space-y-2',
        c.resolved_at ? 'bg-muted/30' : 'bg-card',
      )}
    >
      {c.anchor_quote && (
        <button
          onClick={() => c.anchor_id && onSelectAnchor?.(c.anchor_id)}
          className={cn(
            'text-xs italic text-left w-full px-2 py-1 rounded border-l-2',
            orphan ? 'border-destructive text-destructive' : 'border-amber-400 text-amber-900 hover:bg-amber-50',
          )}
          title={orphan ? 'Anchor hilang' : 'Klik untuk lompat ke teks'}
        >
          {orphan && '⚠ '} "{c.anchor_quote}"
        </button>
      )}
      <CommentRow row={c} currentUserId={currentUserId} setBody={setBody} del={del} react={react} headerAction={resolveAction} />
      {(c.replies ?? []).map((r) => (
        <div key={r.id} className="ml-4 border-l pl-3">
          <CommentRow row={r} currentUserId={currentUserId} setBody={setBody} del={del} react={react} />
        </div>
      ))}
      <div className="flex items-center gap-2">
        <input
          value={reply}
          onChange={(e) => setReply(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); submitReply(); } }}
          placeholder="Balas…"
          className="flex-1 text-sm px-2 py-1 border rounded bg-background"
        />
      </div>
    </div>
  );
}

function CommentRow({ row, currentUserId, setBody, del, react, headerAction }: {
  row: Comment;
  currentUserId: number;
  setBody: UseMutationResult<Comment, Error, { cid: number; body_json: JsonDoc }>;
  del: UseMutationResult<void, Error, number>;
  react: UseMutationResult<{ added: boolean }, Error, { cid: number; emoji: string }>;
  /** Rendered next to the kebab — used for the top-level resolve toggle. */
  headerAction?: React.ReactNode;
}) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(row.body_text);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const mine = row.author_id === currentUserId;
  const deleted = row.deleted_at != null;

  const submitEdit = (v: string) => {
    const body_json: JsonDoc = {
      type: 'doc',
      content: [{ type: 'paragraph', content: [{ type: 'text', text: v }] }],
    };
    setBody.mutate({ cid: row.id, body_json });
  };

  if (editing) {
    return (
      <div className="flex items-start gap-2">
        <span className="inline-block h-2 w-2 rounded-full mt-2 shrink-0" style={{ backgroundColor: userColor(row.author_id) }} />
        <div className="flex-1 min-w-0">
          <div className="text-xs text-muted-foreground mb-0.5">
            {row.author_username} · {ts(row.created_at)}{row.edited_at && ' · diedit'}
          </div>
          <textarea
            autoFocus
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onBlur={() => {
              const v = draft.trim();
              if (v && v !== row.body_text) submitEdit(v);
              setEditing(false);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') { setEditing(false); setDraft(row.body_text); }
              if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
                e.preventDefault();
                const v = draft.trim();
                if (v) submitEdit(v);
                setEditing(false);
              }
            }}
            className="w-full text-sm bg-transparent border rounded p-1.5 outline-none focus:ring-1 focus:ring-ring"
            rows={2}
          />
        </div>
      </div>
    );
  }

  return (
    <div className="flex items-start gap-2 group">
      <span className="inline-block h-2 w-2 rounded-full mt-2 shrink-0" style={{ backgroundColor: userColor(row.author_id) }} />
      <div className="flex-1 min-w-0">
        <div className="text-xs text-muted-foreground mb-0.5">
          {row.author_username} · {ts(row.created_at)}{row.edited_at && ' · diedit'}
        </div>
        <div className={cn('text-sm whitespace-pre-wrap break-words', deleted && 'italic text-muted-foreground')}>
          {row.body_text}
        </div>
        {!deleted && (
          <ReactionsRow row={row} react={react} />
        )}
      </div>
      <div className="flex items-center gap-0.5 shrink-0">
        {headerAction}
        {mine && !deleted && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                variant="ghost" size="icon"
                className="h-6 w-6 opacity-0 group-hover:opacity-100 data-[state=open]:opacity-100"
                aria-label="Aksi komentar"
              >
                <MoreVertical className="h-3.5 w-3.5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={() => { setDraft(row.body_text); setEditing(true); }}>
                <Pencil className="h-3.5 w-3.5 mr-2" /> Edit
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => setConfirmDelete(true)} className="text-destructive focus:text-destructive">
                <Trash2 className="h-3.5 w-3.5 mr-2" /> Delete
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title="Hapus komentar?"
        description={row.parent_id == null
          ? 'Komentar ini akan ditandai sebagai dihapus.'
          : 'Balasan ini akan ditandai sebagai dihapus dan tidak bisa dikembalikan.'}
        confirmLabel="Hapus"
        destructive
        onConfirm={() => { del.mutate(row.id); setConfirmDelete(false); }}
      />
    </div>
  );
}

function ReactionsRow({ row, react }: {
  row: Comment;
  react: UseMutationResult<{ added: boolean }, Error, { cid: number; emoji: string }>;
}) {
  const [pickerOpen, setPickerOpen] = useState(false);
  const has = (e: string) => row.reactions.find((r) => r.emoji === e);
  return (
    <div className="flex flex-wrap items-center gap-1 mt-1.5">
      {row.reactions.map((r) => {
        const names = r.users.map((u) => u.username);
        const tooltip = names.length === 0
          ? ''
          : `${names.join(', ')} ${r.reacted_by_me ? '(termasuk Anda)' : ''}\nKlik untuk ${r.reacted_by_me ? 'batalkan' : 'tambah'} reaksi`;
        return (
          <button
            key={r.emoji}
            onClick={() => react.mutate({ cid: row.id, emoji: r.emoji })}
            className={cn(
              'inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full border text-xs transition-colors',
              r.reacted_by_me
                ? 'bg-primary/10 border-primary/30 text-foreground'
                : 'bg-muted/40 border-transparent hover:bg-muted',
            )}
            title={tooltip}
          >
            <span>{r.emoji}</span>
            <span className="tabular-nums">{r.count}</span>
          </button>
        );
      })}
      <Popover open={pickerOpen} onOpenChange={setPickerOpen}>
        <PopoverTrigger asChild>
          <button
            className="inline-flex items-center justify-center h-6 w-6 rounded-full text-muted-foreground hover:bg-muted opacity-0 group-hover:opacity-100 data-[state=open]:opacity-100"
            aria-label="Tambah reaksi"
            title="Tambah reaksi"
          >
            <SmilePlus className="h-3.5 w-3.5" />
          </button>
        </PopoverTrigger>
        <PopoverContent align="start" className="w-auto p-1 flex gap-0.5">
          {ALLOWED_EMOJIS.map((e) => (
            <button
              key={e}
              onClick={() => {
                react.mutate({ cid: row.id, emoji: e });
                setPickerOpen(false);
              }}
              className={cn(
                'h-8 w-8 rounded hover:bg-muted text-lg leading-none flex items-center justify-center',
                has(e)?.reacted_by_me && 'bg-primary/10',
              )}
              title={e}
            >
              {e}
            </button>
          ))}
        </PopoverContent>
      </Popover>
    </div>
  );
}
