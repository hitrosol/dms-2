import { FileText, ShieldCheck } from 'lucide-react';
import { Badge } from '@/ui/badge';
import { Card } from '@/ui/card';
import type { Template } from '@/api/sp3-template';

const TYPE_LABEL: Record<string, string> = {
  kebijakan: 'Kebijakan',
  sop: 'SOP',
  juknis: 'Juknis',
};

interface Props {
  template: Template;
  selected?: boolean;
  onClick?: (t: Template) => void;
  /** When true, render with a slightly more prominent border/shadow for the
   *  picker grid. Default true. */
  interactive?: boolean;
}

export function TemplateCard({ template: t, selected = false, onClick, interactive = true }: Props) {
  const isSystem = t.workspace_id == null;
  return (
    <Card
      role={onClick ? 'button' : undefined}
      tabIndex={onClick ? 0 : undefined}
      onClick={onClick ? () => onClick(t) : undefined}
      onKeyDown={(e) => {
        if (!onClick) return;
        if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onClick(t); }
      }}
      className={
        'p-4 transition-shadow flex flex-col gap-2 ' +
        (interactive ? 'cursor-pointer hover:shadow-md ' : '') +
        (selected ? 'ring-2 ring-primary shadow-md' : '')
      }
    >
      <div className="flex items-start gap-3">
        <FileText className="h-5 w-5 text-muted-foreground shrink-0 mt-0.5" />
        <div className="min-w-0 flex-1">
          <div className="font-medium leading-snug truncate">{t.name}</div>
          <div className="mt-1 flex flex-wrap items-center gap-1.5">
            <Badge variant="outline" className="uppercase text-[10px] tracking-wide">
              {TYPE_LABEL[t.type] ?? t.type}
            </Badge>
            {isSystem && (
              <Badge variant="secondary" className="text-[10px] inline-flex items-center gap-1">
                <ShieldCheck className="h-3 w-3" /> Bawaan
              </Badge>
            )}
          </div>
        </div>
      </div>
    </Card>
  );
}
