import { useEffect, useRef } from 'react';
import type { Awareness } from 'y-protocols/awareness';
import { useQueryClient } from '@tanstack/react-query';

// Broadcast/listen to a `commentsTouch: number` field on Yjs awareness so peers
// invalidate their comment query cache after each mutation. Coalesced via a
// ref so multiple awareness changes within the debounce window collapse to
// one refetch.
export function useCommentsSync(awareness: Awareness | null | undefined, docId: number) {
  const qc = useQueryClient();
  const lastSeen = useRef<number>(0);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    if (!awareness) return;
    const onChange = () => {
      let max = 0;
      awareness.getStates().forEach((state) => {
        const t = (state as { commentsTouch?: number }).commentsTouch ?? 0;
        if (t > max) max = t;
      });
      if (max > lastSeen.current) {
        lastSeen.current = max;
        if (timer.current) clearTimeout(timer.current);
        timer.current = setTimeout(() => {
          qc.invalidateQueries({ queryKey: ['sp3-comments', docId] });
        }, 300);
      }
    };
    awareness.on('change', onChange);
    return () => {
      awareness.off('change', onChange);
      if (timer.current) clearTimeout(timer.current);
    };
  }, [awareness, docId, qc]);

  // Caller invokes this after their own mutation to nudge peers.
  return {
    notify: () => {
      if (!awareness) return;
      awareness.setLocalStateField('commentsTouch', Date.now());
    },
  };
}
