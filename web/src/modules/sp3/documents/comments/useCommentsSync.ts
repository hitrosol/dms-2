import { useEffect, useRef } from 'react';
import type { Awareness } from 'y-protocols/awareness';
import { useQueryClient } from '@tanstack/react-query';

/**
 * useCommentsSync wires comment + mention cache invalidation to Yjs awareness.
 * Two parallel "touch" fields are observed: commentsTouch and mentionsTouch.
 * Coalesced via a single 300ms debounce timer.
 */
export function useCommentsSync(awareness: Awareness | null | undefined, docId: number) {
  const qc = useQueryClient();
  const lastCommentsSeen = useRef<number>(0);
  const lastMentionsSeen = useRef<number>(0);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const wantCommentsRefetch = useRef(false);
  const wantMentionsRefetch = useRef(false);

  useEffect(() => {
    if (!awareness) return;
    const onChange = () => {
      let maxC = 0, maxM = 0;
      awareness.getStates().forEach((state) => {
        const c = (state as { commentsTouch?: number }).commentsTouch ?? 0;
        if (c > maxC) maxC = c;
        const m = (state as { mentionsTouch?: number }).mentionsTouch ?? 0;
        if (m > maxM) maxM = m;
      });
      if (maxC > lastCommentsSeen.current) {
        lastCommentsSeen.current = maxC;
        wantCommentsRefetch.current = true;
      }
      if (maxM > lastMentionsSeen.current) {
        lastMentionsSeen.current = maxM;
        wantMentionsRefetch.current = true;
      }
      if (wantCommentsRefetch.current || wantMentionsRefetch.current) {
        if (timer.current) clearTimeout(timer.current);
        timer.current = setTimeout(() => {
          if (wantCommentsRefetch.current) {
            qc.invalidateQueries({ queryKey: ['sp3-comments', docId] });
            wantCommentsRefetch.current = false;
          }
          if (wantMentionsRefetch.current) {
            qc.invalidateQueries({ queryKey: ['sp3-mentions', docId] });
            wantMentionsRefetch.current = false;
          }
        }, 300);
      }
    };
    awareness.on('change', onChange);
    return () => {
      awareness.off('change', onChange);
      if (timer.current) clearTimeout(timer.current);
    };
  }, [awareness, docId, qc]);

  return {
    notify: () => {
      if (!awareness) return;
      awareness.setLocalStateField('commentsTouch', Date.now());
    },
    notifyMentions: () => {
      if (!awareness) return;
      awareness.setLocalStateField('mentionsTouch', Date.now());
    },
  };
}
