import { useMemo } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { listMentionsForMe, markMentionSeen, type ForMeMention } from '@/api/sp3-mention';

export function useMentions(docId: number) {
  const qc = useQueryClient();
  const list = useQuery({
    queryKey: ['sp3-mentions', docId],
    queryFn: () => listMentionsForMe(docId, false),
  });
  const seen = useMutation({
    mutationFn: (id: number) => markMentionSeen(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-mentions', docId] }),
  });

  const mentionsByComment = useMemo(() => {
    const m = new Map<number, ForMeMention[]>();
    for (const x of list.data ?? []) {
      if (x.comment_id != null) {
        const arr = m.get(x.comment_id) ?? [];
        arr.push(x);
        m.set(x.comment_id, arr);
      }
    }
    return m;
  }, [list.data]);

  const unseenCount = (list.data ?? []).filter((m) => !m.seen_at).length;

  return { items: list.data ?? [], mentionsByComment, unseenCount, markSeen: seen.mutate };
}
