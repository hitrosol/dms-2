import { Node, mergeAttributes } from '@tiptap/core';
import { ReactNodeViewRenderer } from '@tiptap/react';
import { PDFNodeView } from './PDFNodeView';

// Embedded PDF block. `src` is the content-addressed filename returned by the
// upload endpoint; the node renders an iframe pointing at the serve URL so
// the browser's native PDF viewer handles paging, search, zoom.

export const PDF_MIN_HEIGHT = 240;
export const PDF_MAX_HEIGHT = 1200;
export const PDF_DEFAULT_HEIGHT = 600;

export interface PDFAttrs {
  src: string;           // filename (without /api/v1/sp3/pdf/ prefix)
  originalName: string;  // for the download suggestion
  caption: string;
  height: number;
}

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    pdfEmbed: {
      insertPDF: (attrs: Partial<PDFAttrs>) => ReturnType;
    };
  }
}

export const PDFNode = Node.create({
  name: 'pdfEmbed',
  group: 'block',
  atom: true,
  draggable: true,
  selectable: true,

  addAttributes() {
    return {
      src: {
        default: '',
        parseHTML: (el) => (el as HTMLElement).getAttribute('data-src') ?? '',
        renderHTML: (attrs) => ({ 'data-src': String(attrs.src ?? '') }),
      },
      originalName: {
        default: '',
        parseHTML: (el) => (el as HTMLElement).getAttribute('data-original-name') ?? '',
        renderHTML: (attrs) => ({ 'data-original-name': String(attrs.originalName ?? '') }),
      },
      caption: {
        default: '',
        parseHTML: (el) => (el as HTMLElement).getAttribute('data-caption') ?? '',
        renderHTML: (attrs) => ({ 'data-caption': String(attrs.caption ?? '') }),
      },
      height: {
        default: PDF_DEFAULT_HEIGHT,
        parseHTML: (el) => {
          const v = (el as HTMLElement).getAttribute('data-height');
          if (!v) return PDF_DEFAULT_HEIGHT;
          const n = parseInt(v, 10);
          if (!Number.isFinite(n)) return PDF_DEFAULT_HEIGHT;
          return Math.min(PDF_MAX_HEIGHT, Math.max(PDF_MIN_HEIGHT, n));
        },
        renderHTML: (attrs) => ({ 'data-height': String(attrs.height ?? PDF_DEFAULT_HEIGHT) }),
      },
    };
  },

  parseHTML() {
    return [{ tag: 'div[data-pdf-embed]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return ['div', mergeAttributes(HTMLAttributes, { 'data-pdf-embed': '', class: 'sp3-pdf-placeholder' })];
  },

  addNodeView() {
    return ReactNodeViewRenderer(PDFNodeView);
  },

  addCommands() {
    return {
      insertPDF:
        (attrs) =>
        ({ chain }) => {
          const full: PDFAttrs = {
            src: attrs.src ?? '',
            originalName: attrs.originalName ?? '',
            caption: attrs.caption ?? '',
            height: attrs.height ?? PDF_DEFAULT_HEIGHT,
          };
          return chain().insertContent({ type: this.name, attrs: full }).run();
        },
    };
  },
});
