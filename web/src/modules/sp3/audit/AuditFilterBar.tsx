import { Input } from '@/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/ui/select';
import type { AuditListFilter } from '@/api/sp3-audit';

const CATEGORY_PREFIX: { label: string; value: string }[] = [
  { label: 'Semua', value: '' },
  { label: 'Dokumen', value: 'doc.' },
  { label: 'Workflow', value: 'workflow.' },
  { label: 'Workspace', value: 'workspace.' },
  { label: 'Komentar', value: 'comment.' },
  { label: 'Ack', value: 'ack.' },
  { label: 'Template', value: 'template.' },
];

interface Props {
  filter: AuditListFilter;
  onChange: (next: AuditListFilter) => void;
  /** Hide certain controls when caller already auto-scopes (per-doc surface). */
  showCategory?: boolean;
  showDateRange?: boolean;
  showActorSearch?: boolean;
}

/**
 * Filter bar used by per-workspace, global, and user-profile audit pages.
 * Per-document timeline doesn't render this — its surface is intrinsically
 * scoped.
 */
export function AuditFilterBar({
  filter, onChange,
  showCategory = true, showDateRange = true, showActorSearch = false,
}: Props) {
  // Radix Select doesn't allow empty-string values; map "" ↔ "_all" for the
  // "Semua" option to keep the underlying filter shape clean.
  const ALL = '_all';
  const categoryValue = filter.action_prefix ?? ALL;

  return (
    <div className="flex flex-wrap items-end gap-3">
      {showCategory && (
        <div className="space-y-1">
          <label className="text-xs text-muted-foreground">Kategori</label>
          <Select
            value={categoryValue === '' ? ALL : categoryValue}
            onValueChange={(v) => onChange({
              ...filter,
              action_prefix: v === ALL ? undefined : v,
              cursor: undefined,
            })}
          >
            <SelectTrigger className="w-44"><SelectValue /></SelectTrigger>
            <SelectContent>
              {CATEGORY_PREFIX.map((c) => (
                <SelectItem key={c.value || ALL} value={c.value || ALL}>
                  {c.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      )}
      {showActorSearch && (
        <div className="space-y-1">
          <label className="text-xs text-muted-foreground">Pelaku (user ID)</label>
          <Input
            type="number"
            value={filter.actor_user_id ?? ''}
            onChange={(e) => {
              const v = e.target.value === '' ? undefined : Number(e.target.value);
              onChange({ ...filter, actor_user_id: v, cursor: undefined });
            }}
            placeholder="ID user"
            className="w-32"
          />
        </div>
      )}
      {showDateRange && (
        <>
          <div className="space-y-1">
            <label className="text-xs text-muted-foreground">Dari</label>
            <Input
              type="date"
              value={filter.from?.slice(0, 10) ?? ''}
              onChange={(e) => {
                const v = e.target.value ? `${e.target.value}T00:00:00Z` : undefined;
                onChange({ ...filter, from: v, cursor: undefined });
              }}
            />
          </div>
          <div className="space-y-1">
            <label className="text-xs text-muted-foreground">Sampai</label>
            <Input
              type="date"
              value={filter.to?.slice(0, 10) ?? ''}
              onChange={(e) => {
                const v = e.target.value ? `${e.target.value}T23:59:59Z` : undefined;
                onChange({ ...filter, to: v, cursor: undefined });
              }}
            />
          </div>
        </>
      )}
    </div>
  );
}
