import { Workflow } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { availableKinds, loadDriver } from './registry';
import type { DiagramKind } from './types';

const ICON_MAP: Record<string, LucideIcon> = {
  Workflow,
};

interface Props {
  onPick: (kind: DiagramKind, defaultSource: string) => void;
  onClose: () => void;
}

export function DiagramKindPicker({ onPick, onClose }: Props) {
  const kinds = availableKinds();

  async function pick(kind: DiagramKind) {
    try {
      const driver = await loadDriver(kind);
      onPick(kind, driver.defaultSource);
    } catch {
      // gagal load driver — biarkan picker terbuka, user bisa coba lagi
    }
  }

  return (
    <div className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg overflow-hidden min-w-[200px]">
      {kinds.map((k) => {
        const label = k === 'mermaid' ? 'Mermaid' : k;
        const iconName = k === 'mermaid' ? 'Workflow' : 'Workflow';
        const Icon = ICON_MAP[iconName] ?? Workflow;
        return (
          <button
            key={k}
            type="button"
            onClick={() => pick(k)}
            className="w-full flex items-center gap-2 px-3 py-2 text-sm text-left hover:bg-muted"
          >
            <Icon className="w-4 h-4 shrink-0" />
            <span>{label}</span>
          </button>
        );
      })}
      <button
        type="button"
        onClick={onClose}
        className="w-full text-xs text-muted-foreground px-3 py-1 text-left hover:bg-muted border-t border-border"
      >
        Batal
      </button>
    </div>
  );
}
