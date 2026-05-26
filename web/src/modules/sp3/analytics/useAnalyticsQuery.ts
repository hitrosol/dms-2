import { useQuery } from '@tanstack/react-query';
import { getSummary, type AnalyticsFilter, type AnalyticsSummary } from '@/api/sp3-analytics';

/**
 * TanStack Query wrapper for the analytics summary. Single fetch — no
 * pagination. Key derives from the full filter so date-range changes
 * trigger a refetch.
 */
export function useAnalyticsQuery(filter: AnalyticsFilter) {
  return useQuery<AnalyticsSummary>({
    queryKey: ['sp3-analytics-summary', filter],
    queryFn: () => getSummary(filter),
    staleTime: 60 * 1000,
  });
}
