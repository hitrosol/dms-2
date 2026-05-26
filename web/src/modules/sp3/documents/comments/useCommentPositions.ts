import { useEffect, useState } from 'react';
import type { Editor } from '@tiptap/react';

export interface Slot {
  id: string;
  top: number;
  height: number;
}

const GAP = 8;

/**
 * resolveCollisions pushes each slot down so that no two overlap. Stable wrt
 * input order — only `top` is mutated. Exported for unit testing once vitest
 * arrives; currently exercised indirectly via the rail.
 */
export function resolveCollisions(slots: Slot[]): Slot[] {
  const sorted = [...slots].sort((a, b) => a.top - b.top);
  for (let i = 1; i < sorted.length; i++) {
    const prev = sorted[i - 1];
    if (sorted[i].top < prev.top + prev.height + GAP) {
      sorted[i] = { ...sorted[i], top: prev.top + prev.height + GAP };
    }
  }
  return sorted;
}

/**
 * useCommentPositions scans the editor DOM for `[data-comment-id]` anchor
 * spans, computes each one's top offset relative to railEl, applies collision
 * resolution, and returns a Map<anchorId, topPx>. Re-runs on editor update,
 * editor container resize, window resize, and scroll. Card heights come from
 * the caller-supplied `heights` map (cards own their refs to measure).
 */
export function useCommentPositions(
  editor: Editor | null,
  railEl: HTMLElement | null,
  heights: Map<string, number>,
): Map<string, number> {
  const [positions, setPositions] = useState<Map<string, number>>(new Map());

  useEffect(() => {
    if (!editor || !railEl) return;
    let raf = 0;
    const measure = () => {
      const dom = editor.view.dom as HTMLElement;
      const railRect = railEl.getBoundingClientRect();
      const anchors = Array.from(dom.querySelectorAll<HTMLElement>('span[data-comment-id]'));
      const slots: Slot[] = anchors.map((el) => ({
        id: el.getAttribute('data-comment-id') ?? '',
        top: el.getBoundingClientRect().top - railRect.top,
        height: heights.get(el.getAttribute('data-comment-id') ?? '') ?? 60,
      })).filter((s) => s.id !== '');
      const resolved = resolveCollisions(slots);
      const m = new Map<string, number>();
      resolved.forEach((s) => m.set(s.id, s.top));
      setPositions(m);
    };
    const schedule = () => {
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(measure);
    };
    measure();
    editor.on('update', schedule);
    const ro = new ResizeObserver(schedule);
    ro.observe(editor.view.dom);
    window.addEventListener('resize', schedule);
    window.addEventListener('scroll', schedule, true);
    return () => {
      editor.off('update', schedule);
      ro.disconnect();
      window.removeEventListener('resize', schedule);
      window.removeEventListener('scroll', schedule, true);
      cancelAnimationFrame(raf);
    };
  }, [editor, railEl, heights]);

  return positions;
}
