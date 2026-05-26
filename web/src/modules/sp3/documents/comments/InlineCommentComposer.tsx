import { useEffect, useRef } from 'react';
import { CommentComposer } from './CommentComposer';
import type { JsonDoc } from './types';

interface Props {
  /** Viewport-relative coords; the popover is `position: fixed`. */
  position: { top: number; left: number };
  authorName: string;
  authorColor: string;
  workspaceId: number;
  onSubmit: (body: JsonDoc) => void;
  onCancel: () => void;
}

// Notion-style inline composer: shows up anchored to the selection right after
// the user clicks the Comment button in the bubble toolbar. Avatar + name on
// top, mini-TipTap editor with mention support, send button at the bottom.
// Cmd/Ctrl+Enter submits, Esc or click-outside cancels.
export function InlineCommentComposer({ position, authorName, authorColor, workspaceId, onSubmit, onCancel }: Props) {
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    // Defer one tick so the click that opened us doesn't immediately close it.
    const handler = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) onCancel();
    };
    const t = setTimeout(() => document.addEventListener('mousedown', handler), 0);
    return () => {
      clearTimeout(t);
      document.removeEventListener('mousedown', handler);
    };
  }, [onCancel]);

  return (
    <div
      ref={ref}
      className="fixed z-50 w-80 bg-popover border rounded-lg shadow-lg p-3 flex flex-col gap-2"
      style={{ top: position.top, left: position.left }}
    >
      <div className="flex items-center gap-2">
        <span
          className="inline-flex h-6 w-6 items-center justify-center rounded-full text-xs font-medium text-white shrink-0"
          style={{ backgroundColor: authorColor }}
        >
          {authorName.charAt(0).toUpperCase()}
        </span>
        <span className="text-sm font-medium truncate">{authorName}</span>
      </div>
      <CommentComposer
        workspaceId={workspaceId}
        autoFocus
        onSubmit={onSubmit}
        onCancel={onCancel}
        placeholder="Tulis komentar… ketik @ untuk mention"
      />
    </div>
  );
}
