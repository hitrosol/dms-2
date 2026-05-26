import { useEffect, useRef, useState } from 'react';
import type { Editor } from '@tiptap/react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { listComments, createComment, updateComment, deleteComment } from '@/api/sp3-comment';
import type { JsonDoc } from './types';
import { CommentCard } from './CommentCard';
import { useCommentPositions } from './useCommentPositions';
import { cn } from '@/lib/utils';

interface Props {
  docId: number;
  workspaceId: number;
  currentUserId: number;
  canWrite: boolean;
  editor: Editor | null;
  /** Sidebar open → rail invisible but column reserved (no layout shift). */
  hidden: boolean;
}

export function CommentMarginRail({ docId, workspaceId, currentUserId, canWrite, editor, hidden }: Props) {
  const qc = useQueryClient();
  const railRef = useRef<HTMLDivElement | null>(null);
  const cardRefs = useRef(new Map<string, HTMLDivElement | null>());
  const [heights, setHeights] = useState<Map<string, number>>(new Map());
  const [activeId, setActiveId] = useState<string | null>(null);

  const list = useQuery({
    queryKey: ['sp3-comments', docId],
    queryFn: () => listComments(docId),
  });

  const active = (list.data ?? []).filter((c) => !c.resolved_at && !c.deleted_at && c.anchor_id);

  // Re-measure card heights whenever the set of active comments or the
  // active expansion state changes.
  useEffect(() => {
    const m = new Map<string, number>();
    cardRefs.current.forEach((el, id) => {
      if (el) m.set(id, el.getBoundingClientRect().height);
    });
    setHeights((prev) => {
      // Value-equality check: avoid new map reference if measurements unchanged.
      // Prevents useCommentPositions from re-running unnecessarily.
      if (prev.size === m.size) {
        let same = true;
        for (const [k, v] of m) {
          if (prev.get(k) !== v) { same = false; break; }
        }
        if (same) return prev;
      }
      return m;
    });
  }, [active.length, activeId]);

  const positions = useCommentPositions(editor, railRef.current, heights);

  const reply = useMutation({
    mutationFn: ({ parent_id, body_json }: { parent_id: number; body_json: JsonDoc }) =>
      createComment(docId, { parent_id, body_json }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setResolved = useMutation({
    mutationFn: ({ cid, resolved }: { cid: number; resolved: boolean }) =>
      updateComment(cid, { resolved }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setBody = useMutation({
    mutationFn: ({ cid, body_json }: { cid: number; body_json: JsonDoc }) =>
      updateComment(cid, { body_json }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const del = useMutation({
    mutationFn: (cid: number) => deleteComment(cid),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });

  return (
    <div
      ref={railRef}
      className={cn('w-72 shrink-0 relative', hidden && 'invisible')}
      style={{ minHeight: '100%' }}
    >
      {active.map((c) => {
        const anchorId = c.anchor_id ?? '';
        const top = positions.get(anchorId);
        if (top === undefined) return null;
        const expanded = activeId === String(c.id);
        return (
          <div
            key={c.id}
            ref={(el) => { cardRefs.current.set(anchorId, el); }}
            style={{ position: 'absolute', top, left: 0 }}
          >
            <CommentCard
              comment={c}
              workspaceId={workspaceId}
              currentUserId={currentUserId}
              canWrite={canWrite}
              expanded={expanded}
              onExpand={() => setActiveId(String(c.id))}
              onCollapse={() => setActiveId(null)}
              onReply={(body_json) => reply.mutate({ parent_id: c.id, body_json })}
              onResolveToggle={() =>
                setResolved.mutate({ cid: c.id, resolved: !c.resolved_at })
              }
              onEdit={(body_json) => setBody.mutate({ cid: c.id, body_json })}
              onDelete={() => del.mutate(c.id)}
              variant="rail"
            />
          </div>
        );
      })}
    </div>
  );
}
