import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '../../../api/client';

export type User = {
  id: number;
  person_id: number;
  username: string;
  active: boolean;
  must_change_password: boolean;
  last_login_at?: string;
};

export type ListMeta = { page: number; page_size: number; total: number; total_pages: number };

export function useUsers(page = 1, pageSize = 20) {
  return useQuery({
    queryKey: ['users', page, pageSize],
    queryFn: async () => {
      const res = await fetch(`/api/v1/users?page=${page}&page_size=${pageSize}`, {
        credentials: 'same-origin',
      });
      const j = await res.json();
      return { items: j.data as User[], meta: j.meta as ListMeta };
    },
  });
}

export function useCreateUser() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { person_id: number; username: string; password: string }) =>
      api<User>('/users', { method: 'POST', body: JSON.stringify(input) }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['users'] }),
  });
}
