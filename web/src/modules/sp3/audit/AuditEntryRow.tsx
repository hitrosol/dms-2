import { useState } from 'react';
import { ChevronDown, ChevronRight } from 'lucide-react';
import type { AuditEntry } from '@/api/sp3-audit';
import { formatAuditAction, formatRelativeID } from './formatAuditAction';

interface Props {
  entry: AuditEntry;
  /** When true, hides the actor name (used in own-activity surface). */
  hideActor?: boolean;
}

export function AuditEntryRow({ entry, hideActor = false }: Props) {
  const [expanded, setExpanded] = useState(false);
  const segments = formatAuditAction(entry);
  const when = formatRelativeID(entry.occurred_at);
  const actorName = entry.actor?.username ?? '(tidak diketahui)';

  return (
    <div className="border-b py-2 text-sm">
      <div className="flex items-start gap-2">
        <button
          onClick={() => setExpanded((v) => !v)}
          className="mt-0.5 text-muted-foreground hover:text-foreground"
          aria-label={expanded ? 'Tutup detail' : 'Buka detail'}
        >
          {expanded ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
        </button>
        <div className="flex-1 min-w-0">
          <div className="leading-snug">
            {!hideActor && <span className="font-medium">{actorName} </span>}
            {segments.map((s, i) =>
              'bold' in s
                ? <strong key={i}>{s.bold}</strong>
                : <span key={i}>{s.text}</span>
            )}
          </div>
          <div className="text-xs text-muted-foreground mt-0.5">{when}</div>
          {expanded && entry.metadata != null && (
            <pre className="mt-2 text-xs bg-muted p-2 rounded max-h-48 overflow-auto">
              {JSON.stringify(entry.metadata, null, 2)}
            </pre>
          )}
        </div>
      </div>
    </div>
  );
}
