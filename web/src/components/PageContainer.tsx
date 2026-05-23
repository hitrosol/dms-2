import { ReactNode } from 'react';
import { cn } from '@/lib/utils';

interface Props {
  children: ReactNode;
  className?: string;
}

export function PageContainer({ children, className }: Props) {
  return (
    <div className={cn('p-8 max-w-[1280px] mx-auto space-y-6', className)}>
      {children}
    </div>
  );
}
