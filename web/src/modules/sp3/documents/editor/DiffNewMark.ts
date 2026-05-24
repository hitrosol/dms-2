import { Mark, mergeAttributes } from '@tiptap/core';

// DiffNew marks text inserted between the previous snapshot and this one.
// Rendered as a tinted background + thin underline in the author's color so
// readers can see "X added these characters" at a glance.
export const DiffNew = Mark.create({
  name: 'diffNew',

  addAttributes() {
    return {
      userId:   { default: null, parseHTML: (el) => el.getAttribute('data-user-id') },
      username: { default: null, parseHTML: (el) => el.getAttribute('data-username') },
      color:    { default: '#888', parseHTML: (el) => el.getAttribute('data-color') ?? '#888' },
    };
  },

  parseHTML() {
    return [{ tag: 'mark[data-diff-new]' }];
  },

  renderHTML({ HTMLAttributes }) {
    const color = (HTMLAttributes.color as string | undefined) ?? '#888';
    return [
      'mark',
      mergeAttributes(
        {
          'data-diff-new': '',
          'data-user-id': HTMLAttributes.userId,
          'data-username': HTMLAttributes.username,
          'data-color': color,
          title: HTMLAttributes.username ? `Diubah oleh ${HTMLAttributes.username}` : 'Perubahan baru',
          style: `background-color: ${color}26; box-shadow: inset 0 -1.5px 0 ${color}; border-radius: 2px; padding: 0 1px;`,
        },
      ),
      0,
    ];
  },
});
