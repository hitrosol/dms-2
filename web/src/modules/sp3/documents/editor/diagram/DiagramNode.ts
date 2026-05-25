import { Node, mergeAttributes } from '@tiptap/core';

const MAX_SOURCE_BYTES = 64 * 1024;

function genId(): string {
  // RFC4122 v4-ish; cukup random untuk identitas node lokal.
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (crypto.getRandomValues(new Uint8Array(1))[0] & 0x0f) | 0;
    const v = c === 'x' ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

function clampSource(source: string, max: number): string {
  // String.length adalah UTF-16 code units; gunakan TextEncoder untuk byte count akurat.
  const enc = new TextEncoder();
  if (enc.encode(source).length <= max) return source;
  const buf = enc.encode(source).slice(0, max);
  return new TextDecoder('utf-8', { fatal: false }).decode(buf);
}

export interface DiagramAttrs {
  diagramId: string | null;
  kind: 'mermaid' | 'excalidraw' | 'drawio';
  source: string;
  version: number;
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
        parseHTML: (el) => (el as HTMLElement).getAttribute('data-source') ?? '',
        renderHTML: (attrs) => {
          const max = MAX_SOURCE_BYTES;
          return { 'data-source': clampSource(String(attrs.source ?? ''), max) };
        },
      },
      version: {
        default: 1,
        parseHTML: (el) => Number((el as HTMLElement).getAttribute('data-version') ?? '1'),
        renderHTML: (attrs) => ({ 'data-version': String(attrs.version ?? 1) }),
      },
    };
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
            source: clampSource(attrs.source ?? '', MAX_SOURCE_BYTES),
            version: attrs.version ?? 1,
          };
          return chain().insertContent({ type: this.name, attrs: full }).run();
        },
    };
  },
});

export const DIAGRAM_MAX_SOURCE_BYTES = MAX_SOURCE_BYTES;
