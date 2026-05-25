// web/src/modules/sp3/documents/editor/diagram/types.ts
import type { ComponentType } from 'react';

export type DiagramKind = 'mermaid' | 'excalidraw' | 'drawio';

export interface DriverViewProps {
  source: string;
  version: number;
  preview: string;  // SVG snapshot for drivers that pre-render (drawio). Empty for Mermaid/Excalidraw.
}

export interface DriverEditorProps {
  source: string;
  version: number;
  onChange: (source: string, extras?: { preview?: string }) => void;
  onClose: () => void;
}

export type ValidateResult = { ok: true } | { ok: false; error: string };

export interface DiagramDriver {
  kind: DiagramKind;
  label: string;
  iconName: string;
  defaultSource: string;
  validate?(source: string): ValidateResult;
  View: ComponentType<DriverViewProps>;
  Editor: ComponentType<DriverEditorProps>;
  maxSourceBytes?: number;
}
