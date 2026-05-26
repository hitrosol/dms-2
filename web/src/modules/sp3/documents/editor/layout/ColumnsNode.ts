import { Node } from '@tiptap/core';

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    sp3Columns: {
      /** Insert a new columns block with N equal-width columns at the cursor.
       *  N must be 2, 3, or 4 — schema enforces. */
      insertColumns: (count: 2 | 3 | 4) => ReturnType;
    };
  }
}

export const ColumnsNode = Node.create({
  name: 'columns',
  group: 'block',
  // ProseMirror schema constraint: 2 to 4 column children required.
  content: 'column{2,4}',
  defining: true,
  selectable: false,

  parseHTML() {
    return [{ tag: 'div[data-sp3-columns]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return [
      'div',
      { ...HTMLAttributes, 'data-sp3-columns': '', class: 'sp3-columns' },
      0,
    ];
  },

  addCommands() {
    return {
      insertColumns: (count) => ({ chain }) => {
        const cols = Array.from({ length: count }, () => ({
          type: 'column',
          content: [{ type: 'paragraph' }],
        }));
        return chain()
          .insertContent({ type: 'columns', content: cols })
          .focus()
          .run();
      },
    };
  },
});
