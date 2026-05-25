import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { fetchTransitions, postTransition } from '@/api/sp3-document';
import type { DocumentStatus } from './types';

export function useWorkflowTransitions(docID: number) {
  return useQuery({
    queryKey: ['sp3-doc-transitions', docID],
    queryFn: () => fetchTransitions(docID),
    staleTime: 5_000,
  });
}

export function useTransitionMutation(docID: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { to: DocumentStatus; note: string }) =>
      postTransition(docID, vars.to, vars.note),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sp3-document', docID] });
      qc.invalidateQueries({ queryKey: ['sp3-doc-transitions', docID] });
      qc.invalidateQueries({ predicate: (q) => q.queryKey[0] === 'sp3-documents' });
    },
  });
}
