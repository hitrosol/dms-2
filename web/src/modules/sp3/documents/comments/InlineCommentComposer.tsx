import { useEffect, useRef, useState } from 'react';

interface Props {
  /** Viewport-relative coords; the popover is `position: fixed`. */
  position: { top: number; left: number };
  authorName: string;
  authorColor: string;
  onSubmit: (body: string) => void;
  onCancel: () => void;
}

// Notion-style inline composer: shows up anchored to the selection right after
// the user clicks the Comment button in the bubble toolbar. Avatar + name on
// top, multi-line textarea, send button at the bottom. Enter submits,
// Shift+Enter inserts a newline, Esc or click-outside cancels.
export function InlineCommentComposer({ position, authorName, authorColor, onSubmit, onCancel }: Props) {
  const [body, setBody] = useState('');
  const ref = useRef<HTMLDivElement>(null);
  const textRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => { textRef.current?.focus(); }, []);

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

  const submit = () => {
    const v = body.trim();
    if (!v) return;
    onSubmit(v);
  };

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
      <textarea
        ref={textRef}
        value={body}
        onChange={(e) => {
          setBody(e.target.value);
          // Auto-grow: reset height then match content. Single row by default;
          // Shift+Enter expands.
          const el = e.target as HTMLTextAreaElement;
          el.style.height = 'auto';
          el.style.height = `${el.scrollHeight}px`;
        }}
        onKeyDown={(e) => {
          if (e.key === 'Escape') { e.preventDefault(); onCancel(); }
          else if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); submit(); }
        }}
        placeholder="Tulis komentar… (Enter kirim, Shift+Enter baris baru)"
        rows={1}
        className="w-full text-sm bg-transparent border-0 outline-none resize-none placeholder:text-muted-foreground/60 leading-snug"
      />
    </div>
  );
}
