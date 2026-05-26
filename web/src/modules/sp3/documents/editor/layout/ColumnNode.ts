import { Node } from '@tiptap/core';

export const ColumnNode = Node.create({
  name: 'column',
  // Whitelist block types that may live inside a column. Crucially does NOT
  // include 'columns' itself, so users cannot nest column-in-column.
  content: '(paragraph|heading|bulletList|orderedList|taskList|blockquote|codeBlock|horizontalRule|image|table|diagram|pdfEmbed)+',
  defining: true,
  selectable: false,

  addAttributes() {
    return {
      width: {
        default: null as number | null,
        parseHTML: (el) => {
          const v = el.getAttribute('data-width');
          return v ? Number(v) : null;
        },
        renderHTML: (attrs) => attrs.width != null ? { 'data-width': String(attrs.width) } : {},
      },
    };
  },

  parseHTML() {
    return [{ tag: 'div[data-sp3-column]' }];
  },

  renderHTML({ HTMLAttributes, node }) {
    const width = node.attrs.width as number | null;
    const style = width != null
      ? `flex: 0 0 ${width}%; min-width: 0;`
      : 'flex: 1 1 0; min-width: 0;';
    return [
      'div',
      { ...HTMLAttributes, 'data-sp3-column': '', class: 'sp3-column', style },
      0,
    ];
  },
});
