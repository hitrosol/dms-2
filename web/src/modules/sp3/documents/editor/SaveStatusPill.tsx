import { Check, Loader2, CircleAlert, Circle } from 'lucide-react';
import { cn } from '@/lib/utils';

export type SaveStatus = 'idle' | 'saving' | 'saved' | 'error';

interface Props {
  status: SaveStatus;
  className?: string;
}

const config = {
  idle:   { icon: Circle,        label: 'Belum disimpan', cls: 'text-muted-foreground' },
  saving: { icon: Loader2,       label: 'Menyimpan...',   cls: 'text-info' },
  saved:  { icon: Check,         label: 'Tersimpan',      cls: 'text-success' },
  error:  { icon: CircleAlert,   label: 'Gagal simpan',   cls: 'text-destructive' },
} satisfies Record<SaveStatus, { icon: typeof Check; label: string; cls: string }>;

export function SaveStatusPill({ status, className }: Props) {
  const { icon: Icon, label, cls } = config[status];
  return (
    <div className={cn('flex items-center gap-1.5 text-xs', cls, className)}>
      <Icon className={cn('w-3.5 h-3.5', status === 'saving' && 'animate-spin')} />
      <span>{label}</span>
    </div>
  );
}
