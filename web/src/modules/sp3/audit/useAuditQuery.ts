import { useInfiniteQuery } from '@tanstack/react-query';
import { listAudit, type AuditListFilter, type AuditListResponse } from '@/api/sp3-audit';

/**
 * Infinite-paginated audit query. Returns flat `entries` array assembled
 * from all loaded pages, plus `hasMore` + `loadMore` for the UI.
 */
export function useAuditQuery(filter: AuditListFilter) {
  const q = useInfiniteQuery<AuditListResponse>({
    queryKey: ['sp3-audit', filter],
    queryFn: ({ pageParam }) =>
      listAudit({ ...filter, cursor: pageParam as string | undefined }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (lastPage) => lastPage.meta.next_cursor || undefined,
  });
  const entries = q.data?.pages.flatMap((p) => p.data) ?? [];
  return {
    entries,
    isLoading: q.isLoading,
    isError: q.isError,
    hasMore: !!q.hasNextPage,
    loadMore: () => q.fetchNextPage(),
    isFetchingMore: q.isFetchingNextPage,
    refetch: q.refetch,
  };
}
