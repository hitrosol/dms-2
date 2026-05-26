import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Search, FileX } from 'lucide-react';
import { Input } from '@/ui/input';
import { Skeleton } from '@/ui/skeleton';
import { listTemplates, type Template, type TemplateType } from '@/api/sp3-template';
import { TemplateCard } from './TemplateCard';

interface Props {
  workspaceId: number;
  /** When set, only templates of this type appear. */
  type?: TemplateType;
  /** Selected template id (controlled). Pass null for blank/empty. */
  selectedId: number | null;
  onSelect: (template: Template | null) => void;
  /** When true, includes a synthetic "Blank document" tile at the top.
   *  Default true. */
  includeBlank?: boolean;
}

/**
 * Browse + pick a template. Templates available = workspace's own +
 * system (workspace_id IS NULL). System templates carry a "Bawaan" badge.
 *
 * The "Blank document" tile selects null — caller decides what to do
 * with no template (CreateDocumentDialog: start with empty body).
 */
export function TemplatePicker({
  workspaceId,
  type,
  selectedId,
  onSelect,
  includeBlank = true,
}: Props) {
  const [q, setQ] = useState('');
  const query = useQuery({
    queryKey: ['sp3-templates', workspaceId, type ?? null],
    queryFn: () => listTemplates(workspaceId, type),
    enabled: Number.isFinite(workspaceId) && workspaceId > 0,
  });

  const filtered = useMemo(() => {
    const all = query.data ?? [];
    if (!q.trim()) return all;
    const needle = q.toLowerCase();
    return all.filter((t) => t.name.toLowerCase().includes(needle));
  }, [query.data, q]);

  if (query.isLoading) {
    return (
      <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
        {Array.from({ length: 6 }).map((_, i) => (
          <Skeleton key={i} className="h-20" />
        ))}
      </div>
    );
  }

  if (query.isError) {
    return (
      <div className="text-sm text-destructive p-4 text-center">
        Gagal memuat template
      </div>
    );
  }

  return (
    <div className="space-y-3">
      <div className="relative">
        <Search className="absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
        <Input
          placeholder="Cari template…"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          className="pl-8"
        />
      </div>

      <div className="grid grid-cols-2 sm:grid-cols-3 gap-3 max-h-[60vh] overflow-y-auto pr-1">
        {includeBlank && (
          <BlankTile selected={selectedId == null} onSelect={() => onSelect(null)} />
        )}
        {filtered.map((t) => (
          <TemplateCard
            key={t.id}
            template={t}
            selected={selectedId === t.id}
            onClick={() => onSelect(t)}
          />
        ))}
      </div>

      {filtered.length === 0 && !includeBlank && (
        <div className="text-sm text-muted-foreground p-6 text-center flex flex-col items-center gap-2">
          <FileX className="h-6 w-6" />
          {q.trim() ? 'Tidak ada template cocok' : 'Belum ada template'}
        </div>
      )}
    </div>
  );
}

function BlankTile({ selected, onSelect }: { selected: boolean; onSelect: () => void }) {
  return (
    <div
      role="button"
      tabIndex={0}
      onClick={onSelect}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onSelect(); }
      }}
      className={
        'rounded-lg border border-dashed p-4 flex flex-col gap-1 cursor-pointer ' +
        'hover:shadow-md transition-shadow ' +
        (selected ? 'ring-2 ring-primary shadow-md border-primary' : 'border-muted-foreground/30')
      }
    >
      <div className="text-2xl">📄</div>
      <div className="font-medium text-sm">Dokumen Kosong</div>
      <div className="text-xs text-muted-foreground">Mulai dari halaman kosong</div>
    </div>
  );
}
