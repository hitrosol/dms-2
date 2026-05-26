import { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { listComments, createComment, updateComment, deleteComment } from '@/api/sp3-comment';
import type { Comment, JsonDoc } from './types';
import { CommentCard } from './CommentCard';
import { useMentions } from './useMentions';
import { Button } from '@/ui/button';
import { X } from 'lucide-react';
import { cn } from '@/lib/utils';

interface Props {
  docId: number;
  workspaceId: number;
  currentUserId: number;
  canWrite: boolean;
  isAnchorAlive: (anchorId: string) => boolean;
  onClose: () => void;
  onSelectAnchor: (anchorId: string) => void;
}

type Status = 'all' | 'open' | 'resolved' | 'deleted';

export function CommentSidebar({ docId, workspaceId, currentUserId, canWrite, isAnchorAlive, onClose, onSelectAnchor }: Props) {
  const qc = useQueryClient();
  const [status, setStatus] = useState<Status>('open');
  const [forMe, setForMe] = useState(false);
  const [activeId, setActiveId] = useState<number | null>(null);

  const list = useQuery({ queryKey: ['sp3-comments', docId], queryFn: () => listComments(docId) });
  const { mentionsByComment, markSeen } = useMentions(docId);

  const all = list.data ?? [];
  // For Deleted filter we want EVERY soft-deleted comment, regardless of orphan/anchor.
  // For other filters we only consider not-deleted comments, with orphans split out.
  const notDeleted = all.filter((c) => !c.deleted_at);
  const deleted = all.filter((c) => c.deleted_at);
  const orphan = notDeleted.filter((c) => c.anchor_id && !isAnchorAlive(c.anchor_id));
  const inDoc = notDeleted.filter((c) => !orphan.includes(c));

  let filtered: Comment[];
  if (status === 'deleted') {
    filtered = deleted;
  } else {
    filtered = inDoc;
    if (status === 'open')     filtered = filtered.filter((c) => !c.resolved_at);
    if (status === 'resolved') filtered = filtered.filter((c) => c.resolved_at);
  }
  if (forMe) filtered = filtered.filter((c) => mentionsByComment.has(c.id));

  const reply = useMutation({
    mutationFn: ({ parent_id, body_json }: { parent_id: number; body_json: JsonDoc }) =>
      createComment(docId, { parent_id, body_json }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setResolved = useMutation({
    mutationFn: ({ cid, resolved }: { cid: number; resolved: boolean }) => updateComment(cid, { resolved }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setBody = useMutation({
    mutationFn: ({ cid, body_json }: { cid: number; body_json: JsonDoc }) => updateComment(cid, { body_json }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const del = useMutation({
    mutationFn: (cid: number) => deleteComment(cid),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });

  function onExpand(c: Comment) {
    setActiveId(c.id);
    if (c.anchor_id) onSelectAnchor(c.anchor_id);
    const ms = mentionsByComment.get(c.id) ?? [];
    setTimeout(() => ms.filter((m) => !m.seen_at).forEach((m) => markSeen(m.id)), 500);
  }

  return (
    <aside className="w-80 shrink-0 border bg-background flex flex-col sticky top-4 self-start max-h-[calc(100vh-2rem)] rounded-md overflow-hidden">
      <header className="px-3 py-2 border-b flex items-center justify-between">
        <h2 className="text-sm font-semibold">Komentar ({filtered.length})</h2>
        <Button variant="ghost" size="icon" onClick={onClose} aria-label="Tutup panel komentar" className="h-7 w-7">
          <X className="h-4 w-4" />
        </Button>
      </header>
      <div className="px-3 py-2 border-b flex items-center gap-2">
        <select
          value={status}
          onChange={(e) => setStatus(e.target.value as Status)}
          className="text-xs border rounded px-2 py-1 bg-background"
        >
          <option value="all">Semua (aktif)</option>
          <option value="open">Open</option>
          <option value="resolved">Resolved</option>
          <option value="deleted">Deleted</option>
        </select>
        <button
          type="button"
          onClick={() => setForMe((v) => !v)}
          disabled={mentionsByComment.size === 0}
          className={cn(
            'text-xs px-2 py-1 rounded-full border',
            forMe && 'bg-primary text-primary-foreground border-primary',
            !forMe && 'bg-background',
            mentionsByComment.size === 0 && 'opacity-50',
          )}
        >
          Untuk saya ({mentionsByComment.size})
        </button>
      </div>

      <div className="flex-1 overflow-auto p-2 space-y-2">
        {filtered.map((c) => (
          <CommentCard
            key={c.id}
            comment={c}
            workspaceId={workspaceId}
            currentUserId={currentUserId}
            canWrite={canWrite}
            expanded={activeId === c.id}
            onExpand={() => onExpand(c)}
            onCollapse={() => setActiveId(null)}
            onReply={(body_json) => reply.mutate({ parent_id: c.id, body_json })}
            onResolveToggle={() => setResolved.mutate({ cid: c.id, resolved: !c.resolved_at })}
            onEdit={(body_json) => setBody.mutate({ cid: c.id, body_json })}
            onDelete={() => del.mutate(c.id)}
            variant="sidebar"
          />
        ))}
        {filtered.length === 0 && (
          <div className="text-xs text-muted-foreground text-center py-6">
            Tidak ada komentar.
          </div>
        )}

        {status !== 'deleted' && orphan.length > 0 && (
          <details className="pt-2 border-t mt-2" open>
            <summary className="text-xs uppercase tracking-wide text-destructive cursor-pointer px-1">
              Original Content Deleted ({orphan.length})
            </summary>
            <div className="mt-2 space-y-2">
              {orphan.map((c) => (
                <CommentCard
                  key={c.id}
                  comment={c}
                  workspaceId={workspaceId}
                  currentUserId={currentUserId}
                  canWrite={canWrite}
                  expanded={activeId === c.id}
                  onExpand={() => setActiveId(c.id)}
                  onCollapse={() => setActiveId(null)}
                  onReply={(body_json) => reply.mutate({ parent_id: c.id, body_json })}
                  onResolveToggle={() => setResolved.mutate({ cid: c.id, resolved: !c.resolved_at })}
                  onEdit={(body_json) => setBody.mutate({ cid: c.id, body_json })}
                  onDelete={() => del.mutate(c.id)}
                  variant="sidebar"
                />
              ))}
            </div>
          </details>
        )}
      </div>
    </aside>
  );
}
