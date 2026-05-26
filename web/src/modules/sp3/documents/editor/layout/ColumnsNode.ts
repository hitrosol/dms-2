import { Node } from '@tiptap/core';
import { ReactNodeViewRenderer } from '@tiptap/react';
import { ColumnsNodeView } from './ColumnsNodeView';

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    sp3Columns: {
      insertColumns: (count: 2 | 3 | 4) => ReturnType;
    };
  }
}

export const ColumnsNode = Node.create({
  name: 'columns',
  group: 'block',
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

  addNodeView() {
    return ReactNodeViewRenderer(ColumnsNodeView);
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
