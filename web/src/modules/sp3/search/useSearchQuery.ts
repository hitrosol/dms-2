import { useQuery } from '@tanstack/react-query';
import { searchWorkspace, searchAll, type SearchHit, type GlobalSearchFilters } from '@/api/sp3-search';

export function useSearchQuery(workspaceId: number, q: string, type: string | null) {
  return useQuery<SearchHit[]>({
    queryKey: ['sp3-search', workspaceId, q, type],
    queryFn: () => searchWorkspace(workspaceId, q, { type: type ?? undefined }),
    enabled: !!q && q.trim().length >= 2,
  });
}

export function useGlobalSearch(q: string, filters: GlobalSearchFilters) {
  return useQuery<SearchHit[]>({
    queryKey: ['sp3-search-global', q, filters.type ?? null, filters.workspace ?? null, filters.status ?? null],
    queryFn: () => searchAll(q, filters),
    enabled: !!q && q.trim().length >= 2,
  });
}
