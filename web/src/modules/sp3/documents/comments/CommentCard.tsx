import { useState } from 'react';
import type { Comment, JsonDoc } from './types';
import { CommentComposer } from './CommentComposer';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { cn } from '@/lib/utils';

interface Props {
  comment: Comment;
  workspaceId: number;
  currentUserId: number;
  canWrite: boolean;
  expanded: boolean;
  onExpand: () => void;
  onCollapse: () => void;
  onReply: (body_json: JsonDoc) => void;
  onResolveToggle: () => void;
  onEdit: (body_json: JsonDoc) => void;
  onDelete: () => void;
  variant?: 'rail' | 'sidebar';
}

export function CommentCard({
  comment, workspaceId, currentUserId, canWrite,
  expanded, onExpand, onCollapse, onReply, onResolveToggle, onEdit, onDelete,
  variant = 'rail',
}: Props) {
  const [editing, setEditing] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const mine = comment.author_id === currentUserId;
  const isReply = comment.parent_id != null;
  const replyCount = comment.replies?.length ?? 0;
  const widthClass = variant === 'rail' ? 'w-72' : 'w-full';
  const testId = variant === 'rail' ? 'comment-margin-card' : 'comment-sidebar-item';

  if (!expanded) {
    return (
      <button
        type="button"
        onClick={onExpand}
        data-testid={testId}
        className={cn(widthClass, 'text-left rounded-md border bg-card shadow-sm hover:shadow transition p-2 space-y-1')}
      >
        <div className="text-xs font-medium">{comment.author_username}</div>
        <div className="text-sm line-clamp-2 text-muted-foreground">{comment.body_text || '(kosong)'}</div>
        {replyCount > 0 && (
          <div className="text-xs text-muted-foreground">{replyCount} balasan</div>
        )}
      </button>
    );
  }

  return (
    <div
      data-testid={testId}
      className={cn(widthClass, 'rounded-md border bg-card shadow-md p-2 space-y-2')}
    >
      <header className="flex items-center justify-between">
        <div className="text-sm font-medium">{comment.author_username}</div>
        <div className="flex items-center gap-1">
          {canWrite && !comment.deleted_at && (
            <button
              type="button"
              onClick={onResolveToggle}
              className="text-xs px-2 py-1 rounded hover:bg-accent"
            >
              {comment.resolved_at ? 'Buka' : 'Selesai'}
            </button>
          )}
          <button type="button" onClick={onCollapse} className="text-xs px-2 py-1 rounded hover:bg-accent" aria-label="Tutup">
            ✕
          </button>
        </div>
      </header>

      {editing ? (
        <CommentComposer
          workspaceId={workspaceId}
          initialJSON={comment.body_json}
          autoFocus
          onSubmit={(j) => { onEdit(j); setEditing(false); }}
          onCancel={() => setEditing(false)}
        />
      ) : (
        <div className="text-sm whitespace-pre-wrap">{comment.body_text}</div>
      )}

      {(comment.replies ?? []).map((r) => (
        <div key={r.id} className="ml-3 border-l pl-2">
          <div className="text-xs font-medium">{r.author_username}</div>
          <div className="text-sm">{r.body_text}</div>
        </div>
      ))}

      {canWrite && !editing && !comment.deleted_at && (
        <CommentComposer
          workspaceId={workspaceId}
          placeholder="Balas… ketik @ untuk mention"
          onSubmit={(j) => onReply(j)}
        />
      )}

      {mine && !editing && !comment.deleted_at && (
        <div className="flex gap-2 text-xs text-muted-foreground">
          <button type="button" onClick={() => setEditing(true)} className="hover:text-foreground">Edit</button>
          <button type="button" onClick={() => setConfirmDelete(true)} className="hover:text-destructive">Hapus</button>
        </div>
      )}

      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title="Hapus komentar?"
        description={isReply
          ? 'Balasan ini akan ditandai sebagai dihapus dan tidak bisa dikembalikan.'
          : 'Komentar ini akan ditandai sebagai dihapus.'}
        confirmLabel="Hapus"
        destructive
        onConfirm={() => { onDelete(); setConfirmDelete(false); }}
      />
    </div>
  );
}
