import { Badge } from '@/ui/badge';
import { cn } from '@/lib/utils';

type Role = 'drafter' | 'reviewer' | 'approver' | 'admin_sp3' | 'user' | string;

const variants: Record<string, string> = {
  drafter: 'bg-info/15 text-info border-transparent',
  reviewer: 'bg-warning/15 text-warning border-transparent',
  approver: 'bg-success/15 text-success border-transparent',
  admin_sp3: 'bg-primary/15 text-primary border-transparent',
  user: 'bg-muted text-muted-foreground border-transparent',
};

interface Props {
  role: Role;
  className?: string;
}

export function RoleBadge({ role, className }: Props) {
  const variant = variants[role] ?? variants.user;
  return (
    <Badge variant="outline" className={cn(variant, 'font-mono font-medium', className)}>
      {role}
    </Badge>
  );
}
