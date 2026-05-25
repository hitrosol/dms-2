import { Workflow, Pencil } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import type { DiagramKind } from './types';

const ICON_MAP: Record<string, LucideIcon> = {
  Workflow,
  Pencil,
};

export interface PickerEntry {
  kind: DiagramKind;
  label: string;
  iconName: string;
  defaultSource: string;
}

interface Props {
  drivers: PickerEntry[];
  onPick: (kind: DiagramKind, defaultSource: string) => void;
  onClose: () => void;
}

export function DiagramKindPicker({ drivers, onPick, onClose }: Props) {
  return (
    <div
      role="menu"
      className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg overflow-hidden min-w-[200px]"
    >
      {drivers.map((d, idx) => {
        const Icon = ICON_MAP[d.iconName] ?? Workflow;
        return (
          <button
            key={d.kind}
            type="button"
            autoFocus={idx === 0}
            onClick={() => onPick(d.kind, d.defaultSource)}
            className="w-full flex items-center gap-2 px-3 py-2 text-sm text-left hover:bg-muted focus:bg-muted focus:outline-none"
          >
            <Icon className="w-4 h-4 shrink-0" />
            <span>{d.label}</span>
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
