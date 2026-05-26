import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Search } from 'lucide-react';
import { Input } from '@/ui/input';

interface Props { workspaceId: number }

export function SearchBar({ workspaceId }: Props) {
  const [q, setQ] = useState('');
  const nav = useNavigate();

  const submit = (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    const term = q.trim();
    if (term.length < 2) return;
    nav(`/sp3/workspaces/${workspaceId}/search?q=${encodeURIComponent(term)}`);
  };

  return (
    <form onSubmit={submit} className="relative">
      <Search className="absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
      <Input
        type="search"
        placeholder="Cari dokumen…"
        className="pl-8 max-w-md"
        value={q}
        onChange={(e) => setQ(e.target.value)}
      />
    </form>
  );
}
