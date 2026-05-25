import { Node, mergeAttributes } from '@tiptap/core';
import { Plugin, PluginKey } from '@tiptap/pm/state';
import { ReactNodeViewRenderer } from '@tiptap/react';
import { DiagramNodeView } from './DiagramNodeView';
import type { DiagramKind } from './types';

export const DIAGRAM_MAX_SOURCE_BYTES = 64 * 1024;

const KIND_MAX_BYTES: Record<DiagramKind, number> = {
  mermaid: 64 * 1024,
  excalidraw: 256 * 1024,
  drawio: 512 * 1024,
};

export function getMaxBytesForKind(kind: DiagramKind): number {
  return KIND_MAX_BYTES[kind] ?? DIAGRAM_MAX_SOURCE_BYTES;
}

function genId(): string {
  // RFC4122 v4-ish; cukup random untuk identitas node lokal.
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (crypto.getRandomValues(new Uint8Array(1))[0] & 0x0f) | 0;
    const v = c === 'x' ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

export function clampSource(source: string, max: number): string {
  // String.length adalah UTF-16 code units; gunakan TextEncoder untuk byte count akurat.
  const enc = new TextEncoder();
  if (enc.encode(source).length <= max) return source;
  const buf = enc.encode(source).slice(0, max);
  return new TextDecoder('utf-8', { fatal: false }).decode(buf);
}

export interface DiagramAttrs {
  diagramId: string | null;
  kind: DiagramKind;
  source: string;
  version: number;
  width: number | null;
  align: 'left' | 'center' | 'right';
  preview: string;
}

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    diagram: {
      insertDiagram: (attrs: Partial<DiagramAttrs>) => ReturnType;
    };
  }
}

export const DiagramNode = Node.create({
  name: 'diagram',
  group: 'block',
  atom: true,
  draggable: true,
  selectable: true,

  addAttributes() {
    return {
      diagramId: {
        default: null,
        parseHTML: (el) => (el as HTMLElement).getAttribute('data-diagram-id'),
        renderHTML: (attrs) => ({ 'data-diagram-id': attrs.diagramId }),
      },
      kind: {
        default: 'mermaid',
        parseHTML: (el) => (el as HTMLElement).getAttribute('data-kind') ?? 'mermaid',
        renderHTML: (attrs) => ({ 'data-kind': attrs.kind }),
      },
      source: {
        default: '',
        parseHTML: (el) => {
          const kind = ((el as HTMLElement).getAttribute('data-kind') ?? 'mermaid') as DiagramKind;
          return clampSource((el as HTMLElement).getAttribute('data-source') ?? '', getMaxBytesForKind(kind));
        },
        renderHTML: (attrs) => ({ 'data-source': String(attrs.source ?? '') }),
      },
      version: {
        default: 1,
        parseHTML: (el) => Number((el as HTMLElement).getAttribute('data-version') ?? '1'),
        renderHTML: (attrs) => ({ 'data-version': String(attrs.version ?? 1) }),
      },
      width: {
        default: null,
        parseHTML: (el) => {
          const v = (el as HTMLElement).getAttribute('data-width');
          if (!v) return null;
          const n = parseInt(v, 10);
          return Number.isFinite(n) && n > 0 ? n : null;
        },
        renderHTML: (attrs) => {
          if (attrs.width == null) return {};
          return { 'data-width': String(attrs.width) };
        },
      },
      align: {
        default: 'left',
        parseHTML: (el) => {
          const v = (el as HTMLElement).getAttribute('data-align');
          return v === 'left' || v === 'center' || v === 'right' ? v : 'left';
        },
        renderHTML: (attrs) => (attrs.align ? { 'data-align': attrs.align } : {}),
      },
      preview: {
        default: '',
        parseHTML: (el) => (el as HTMLElement).getAttribute('data-preview') ?? '',
        renderHTML: (attrs) => (attrs.preview ? { 'data-preview': String(attrs.preview) } : {}),
      },
    };
  },

  addNodeView() {
    return ReactNodeViewRenderer(DiagramNodeView);
  },

  parseHTML() {
    return [{ tag: 'div[data-diagram-id]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return ['div', mergeAttributes(HTMLAttributes, { class: 'sp3-diagram-placeholder' })];
  },

  addCommands() {
    return {
      insertDiagram:
        (attrs) =>
        ({ chain }) => {
          const full: DiagramAttrs = {
            diagramId: attrs.diagramId ?? genId(),
            kind: attrs.kind ?? 'mermaid',
            source: clampSource(attrs.source ?? '', getMaxBytesForKind(attrs.kind ?? 'mermaid')),
            version: attrs.version ?? 1,
            width: attrs.width ?? null,
            align: attrs.align ?? 'left',
            preview: attrs.preview ?? '',
          };
          return chain().insertContent({ type: this.name, attrs: full }).run();
        },
    };
  },

  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: new PluginKey('diagramSourceCap'),
        appendTransaction: (transactions, _oldState, newState) => {
          if (!transactions.some((t) => t.docChanged)) return null;
          const tr = newState.tr;
          let changed = false;
          newState.doc.descendants((node, pos) => {
            if (node.type.name !== 'diagram') return true;
            const src = String(node.attrs.source ?? '');
            const kind = (node.attrs.kind as DiagramKind) ?? 'mermaid';
            const clamped = clampSource(src, getMaxBytesForKind(kind));
            if (clamped !== src) {
              tr.setNodeMarkup(pos, undefined, { ...node.attrs, source: clamped });
              changed = true;
            }
            return true;
          });
          return changed ? tr : null;
        },
      }),
      new Plugin({
        key: new PluginKey('diagramIdUniq'),
        appendTransaction: (transactions, _oldState, newState) => {
          if (!transactions.some((t) => t.docChanged)) return null;
          const seen = new Set<string>();
          const tr = newState.tr;
          let changed = false;
          newState.doc.descendants((node, pos) => {
            if (node.type.name !== 'diagram') return true;
            const id = node.attrs.diagramId as string | null;
            if (!id || seen.has(id)) {
              const newId = genId();
              tr.setNodeMarkup(pos, undefined, { ...node.attrs, diagramId: newId });
              seen.add(newId);
              changed = true;
            } else {
              seen.add(id);
            }
            return true;
          });
          return changed ? tr : null;
        },
      }),
    ];
  },
});
