import { Mark, mergeAttributes } from '@tiptap/core';

export const CommentMark = Mark.create({
  name: 'comment',
  inclusive: false, // user-extension at end of mark range doesn't extend it
  addAttributes() {
    return {
      id: {
        default: null,
        parseHTML: (el) => el.getAttribute('data-comment-id'),
        renderHTML: (attrs) => attrs.id ? { 'data-comment-id': attrs.id } : {},
      },
      resolved: {
        default: false,
        parseHTML: (el) => el.getAttribute('data-comment-resolved') === 'true',
        renderHTML: (attrs) => ({ 'data-comment-resolved': String(!!attrs.resolved) }),
      },
    };
  },
  parseHTML() {
    return [{ tag: 'span[data-comment-id]' }];
  },
  renderHTML({ HTMLAttributes }) {
    const resolved = HTMLAttributes['data-comment-resolved'] === 'true';
    return ['span', mergeAttributes(HTMLAttributes, {
      class: resolved ? 'sp3-comment sp3-comment-resolved' : 'sp3-comment',
      role: 'button',
      tabindex: '0',
    }), 0];
  },
});
