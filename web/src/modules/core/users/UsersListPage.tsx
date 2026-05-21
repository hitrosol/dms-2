import { useState } from 'react';
import { useUsers } from './api';

export function UsersListPage() {
  const [page, setPage] = useState(1);
  const { data, isLoading, error } = useUsers(page, 20);

  if (isLoading) return <div>Loading…</div>;
  if (error) return <div className="text-red-400">Error: {String(error)}</div>;

  return (
    <div>
      <h1 className="text-xl font-semibold mb-4">Users</h1>
      <table className="w-full text-sm">
        <thead>
          <tr className="text-left text-white/60 border-b border-white/10">
            <th className="py-2">ID</th>
            <th>Username</th>
            <th>Active</th>
            <th>Must Change PW</th>
          </tr>
        </thead>
        <tbody>
          {data?.items.map((u) => (
            <tr key={u.id} className="border-b border-white/5">
              <td className="py-2">{u.id}</td>
              <td>{u.username}</td>
              <td>{u.active ? 'Yes' : 'No'}</td>
              <td>{u.must_change_password ? 'Yes' : 'No'}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="mt-4 flex gap-2 text-sm items-center">
        <button
          className="px-2 py-1 bg-slate-800 rounded disabled:opacity-50"
          onClick={() => setPage((p) => Math.max(1, p - 1))}
          disabled={page === 1}
        >Prev</button>
        <span>Page {page} / {data?.meta.total_pages ?? 1}</span>
        <button
          className="px-2 py-1 bg-slate-800 rounded disabled:opacity-50"
          onClick={() => setPage((p) => p + 1)}
          disabled={page >= (data?.meta.total_pages ?? 1)}
        >Next</button>
      </div>
    </div>
  );
}
