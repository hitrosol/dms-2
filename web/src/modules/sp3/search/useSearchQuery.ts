import { useQuery } from '@tanstack/react-query';
import { searchWorkspace, searchAll, type SearchHit } from '@/api/sp3-search';

export function useSearchQuery(workspaceId: number, q: string, type: string | null) {
  return useQuery<SearchHit[]>({
    queryKey: ['sp3-search', workspaceId, q, type],
    queryFn: () => searchWorkspace(workspaceId, q, { type: type ?? undefined }),
    enabled: !!q && q.trim().length >= 2,
  });
}

export function useGlobalSearch(q: string, type: string | null) {
  return useQuery<SearchHit[]>({
    queryKey: ['sp3-search-global', q, type],
    queryFn: () => searchAll(q, { type: type ?? undefined }),
    enabled: !!q && q.trim().length >= 2,
  });
}
