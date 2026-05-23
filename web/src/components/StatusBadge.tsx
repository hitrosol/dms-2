import { Badge } from '@/ui/badge';
import { cn } from '@/lib/utils';

type Status = 'aktif' | 'nonaktif' | 'draft' | 'approved' | 'archived';

const variants: Record<Status, string> = {
  aktif: 'bg-success/15 text-success border-transparent',
  nonaktif: 'bg-muted text-muted-foreground border-transparent',
  draft: 'bg-warning/15 text-warning border-transparent',
  approved: 'bg-success/15 text-success border-transparent',
  archived: 'bg-muted text-muted-foreground border-transparent',
};

const labels: Record<Status, string> = {
  aktif: 'Aktif',
  nonaktif: 'Nonaktif',
  draft: 'Draft',
  approved: 'Approved',
  archived: 'Archived',
};

interface Props {
  status: Status;
  className?: string;
}

export function StatusBadge({ status, className }: Props) {
  return (
    <Badge variant="outline" className={cn(variants[status], 'font-medium', className)}>
      {labels[status]}
    </Badge>
  );
}
