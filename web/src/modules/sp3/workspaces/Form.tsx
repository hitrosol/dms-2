import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from 'react-router-dom';
import { createWorkspace } from '../../../api/sp3-workspace';

export function WorkspaceNew() {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [description, setDescription] = useState('');
  const [pattern, setPattern] = useState('{TYPE}/{DEPT}/{YYYY}/{NNN}');

  const mut = useMutation({
    mutationFn: () => createWorkspace({
      name, slug,
      description: description || undefined,
      numbering_pattern: pattern || undefined,
    }),
    onSuccess: (ws) => {
      qc.invalidateQueries({ queryKey: ['sp3-workspaces'] });
      navigate(`/sp3/workspaces/${ws.id}`);
    },
  });

  // Auto-derive slug from name (lowercase, dashed)
  const onNameChange = (v: string) => {
    setName(v);
    if (!slug || slug === toSlug(name)) {
      setSlug(toSlug(v));
    }
  };

  return (
    <div className="p-6 max-w-2xl">
      <h1 className="text-2xl font-semibold mb-4">Workspace Baru</h1>
      <form onSubmit={(e) => { e.preventDefault(); mut.mutate(); }} className="space-y-4">
        <div>
          <label className="block text-sm font-medium mb-1">Nama Workspace</label>
          <input value={name} onChange={(e) => onNameChange(e.target.value)} required
            className="w-full border rounded px-3 py-2" placeholder="HRD Workspace" />
        </div>
        <div>
          <label className="block text-sm font-medium mb-1">Slug</label>
          <input value={slug} onChange={(e) => setSlug(e.target.value)} required
            pattern="^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$"
            className="w-full border rounded px-3 py-2 font-mono text-sm" placeholder="hrd" />
          <div className="text-xs text-gray-500 mt-1">Hanya huruf kecil, angka, dan tanda hubung (-).</div>
        </div>
        <div>
          <label className="block text-sm font-medium mb-1">Deskripsi (opsional)</label>
          <textarea value={description} onChange={(e) => setDescription(e.target.value)}
            rows={3} className="w-full border rounded px-3 py-2" />
        </div>
        <div>
          <label className="block text-sm font-medium mb-1">Pola Penomoran</label>
          <input value={pattern} onChange={(e) => setPattern(e.target.value)}
            className="w-full border rounded px-3 py-2 font-mono text-sm" />
          <div className="text-xs text-gray-500 mt-1">
            Placeholder: <code>{'{TYPE}'}</code>, <code>{'{DEPT}'}</code>, <code>{'{YYYY}'}</code>, <code>{'{NNN}'}</code>
          </div>
        </div>

        {mut.error && <div className="text-red-600 text-sm">{(mut.error as Error).message}</div>}

        <div className="flex gap-2">
          <button type="submit" disabled={mut.isPending}
            className="px-4 py-2 bg-blue-600 text-white rounded hover:bg-blue-700 disabled:opacity-50">
            {mut.isPending ? 'Menyimpan…' : 'Simpan'}
          </button>
          <button type="button" onClick={() => navigate('/sp3/workspaces')}
            className="px-4 py-2 border rounded hover:bg-gray-50">Batal</button>
        </div>
      </form>
    </div>
  );
}

function toSlug(s: string): string {
  return s.toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .replace(/-{2,}/g, '-');
}
