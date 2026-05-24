import { useState } from 'react';
import { useQuery, useMutation, useQueryClient, type UseMutationResult } from '@tanstack/react-query';
import { Button } from '@/ui/button';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';
import { listComments, createComment, updateComment, deleteComment } from '@/api/sp3-comment';
import type { Comment } from './types';
import { X, Check, Undo2, MoreVertical } from 'lucide-react';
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
    mutationFn: (input: { parent_id: number; body: string }) => createComment(docId, input),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setBody = useMutation({
    mutationFn: ({ cid, body }: { cid: number; body: string }) => updateComment(cid, { body }),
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
            post={post} setBody={setBody} setResolved={setResolved} del={del}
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
                  post={post} setBody={setBody} setResolved={setResolved} del={del}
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
  post: UseMutationResult<Comment, Error, { parent_id: number; body: string }>;
  setBody: UseMutationResult<Comment, Error, { cid: number; body: string }>;
  setResolved: UseMutationResult<Comment, Error, { cid: number; resolved: boolean }>;
  del: UseMutationResult<void, Error, number>;
}

function Thread({ c, currentUserId, canWrite, onSelectAnchor, isAnchorAlive, post, setBody, setResolved, del }: ThreadProps) {
  const [reply, setReply] = useState('');
  const orphan = c.anchor_id != null && isAnchorAlive ? !isAnchorAlive(c.anchor_id) : false;

  const submitReply = () => {
    const v = reply.trim();
    if (!v) return;
    post.mutate({ parent_id: c.id, body: v });
    setReply('');
  };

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
      <CommentRow row={c} currentUserId={currentUserId} setBody={setBody} del={del} />
      {(c.replies ?? []).map((r) => (
        <div key={r.id} className="ml-4 border-l pl-3">
          <CommentRow row={r} currentUserId={currentUserId} setBody={setBody} del={del} />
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
        {canWrite && !c.resolved_at && (
          <Button
            size="sm" variant="ghost"
            onClick={() => setResolved.mutate({ cid: c.id, resolved: true })}
            title="Tandai selesai"
          >
            <Check className="h-4 w-4" />
          </Button>
        )}
        {canWrite && c.resolved_at && (
          <Button
            size="sm" variant="ghost"
            onClick={() => setResolved.mutate({ cid: c.id, resolved: false })}
            title="Buka kembali"
          >
            <Undo2 className="h-4 w-4" />
          </Button>
        )}
      </div>
    </div>
  );
}

function CommentRow({ row, currentUserId, setBody, del }: {
  row: Comment;
  currentUserId: number;
  setBody: UseMutationResult<Comment, Error, { cid: number; body: string }>;
  del: UseMutationResult<void, Error, number>;
}) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(row.body);
  const mine = row.author_id === currentUserId;
  const deleted = row.deleted_at != null;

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
              if (v && v !== row.body) setBody.mutate({ cid: row.id, body: v });
              setEditing(false);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') { setEditing(false); setDraft(row.body); }
              if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
                e.preventDefault();
                const v = draft.trim();
                if (v) setBody.mutate({ cid: row.id, body: v });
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
          {row.body}
        </div>
      </div>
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
            <DropdownMenuItem onSelect={() => { setDraft(row.body); setEditing(true); }}>
              Edit
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => del.mutate(row.id)}>
              Hapus
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </div>
  );
}
