import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { fetchWorkspaces } from '../../../api/sp3-workspace';

export function WorkspaceList() {
  const { data, isLoading, error } = useQuery({
    queryKey: ['sp3-workspaces'],
    queryFn: fetchWorkspaces,
  });

  if (isLoading) return <div className="p-6">Memuat…</div>;
  if (error) return <div className="p-6 text-red-600">Gagal memuat: {(error as Error).message}</div>;

  return (
    <div className="p-6">
      <div className="flex items-center justify-between mb-4">
        <h1 className="text-2xl font-semibold">Workspace</h1>
        <Link to="/sp3/workspaces/new"
          className="px-4 py-2 bg-blue-600 text-white rounded hover:bg-blue-700">
          + Workspace Baru
        </Link>
      </div>

      {(!data || data.length === 0) ? (
        <div className="text-gray-500 italic">
          Belum ada workspace. Buat workspace pertama untuk mulai mengelola dokumen.
        </div>
      ) : (
        <ul className="divide-y border rounded">
          {data.map((ws) => (
            <li key={ws.id} className="p-4 hover:bg-gray-50">
              <Link to={`/sp3/workspaces/${ws.id}`} className="block">
                <div className="font-medium">{ws.name}</div>
                <div className="text-sm text-gray-600">{ws.slug}</div>
                {ws.description && (
                  <div className="text-sm text-gray-500 mt-1">{ws.description}</div>
                )}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
