// web/src/modules/sp3/documents/comments/MentionExtension.ts
import Mention from '@tiptap/extension-mention';
import { makeMentionSuggestion } from './MentionSuggestion';

export function configureSP3Mention(workspaceIdProvider: () => number) {
  return Mention.extend({
    addAttributes() {
      return {
        user_id: {
          default: null,
          parseHTML: (el) => {
            const v = el.getAttribute('data-mention-user-id');
            return v ? Number(v) : null;
          },
          renderHTML: (attrs) => {
            if (attrs.user_id == null) return {};
            return { 'data-mention-user-id': String(attrs.user_id) };
          },
        },
        label: {
          default: null,
          parseHTML: (el) => el.getAttribute('data-mention-label'),
          renderHTML: (attrs) => {
            if (!attrs.label) return {};
            return { 'data-mention-label': attrs.label };
          },
        },
      };
    },
  }).configure({
    HTMLAttributes: { class: 'sp3-mention' },
    suggestion: makeMentionSuggestion(workspaceIdProvider),
    renderHTML({ options, node }) {
      const id = (node.attrs as { user_id?: number }).user_id;
      const label = (node.attrs as { label?: string }).label ?? (id != null ? String(id) : '');
      return [
        'span',
        {
          class: (options.HTMLAttributes as { class?: string }).class ?? 'sp3-mention',
          'data-mention-user-id': id != null ? String(id) : '',
          'data-mention-label': label,
        },
        `@${label}`,
      ];
    },
  });
}
