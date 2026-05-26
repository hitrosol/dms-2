import { useQuery } from '@tanstack/react-query';
import { listImports, type ImportListRow } from '@/api/sp3-import';

export function useImportListQuery(workspaceId: number, options: { refetchInterval?: number } = {}) {
  return useQuery<ImportListRow[]>({
    queryKey: ['sp3-imports', workspaceId],
    queryFn: () => listImports(workspaceId),
    refetchInterval: options.refetchInterval,
    enabled: Number.isFinite(workspaceId) && workspaceId > 0,
  });
}
