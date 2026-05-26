// web/src/modules/sp3/documents/comments/MentionExtension.ts
import Mention from '@tiptap/extension-mention';
import { makeMentionSuggestion } from './MentionSuggestion';

export function configureSP3Mention(workspaceIdProvider: () => number) {
  return Mention.configure({
    HTMLAttributes: { class: 'sp3-mention' },
    suggestion: makeMentionSuggestion(workspaceIdProvider),
    renderHTML({ options, node }) {
      const id = (node.attrs as { id?: number | string }).id;
      const label = (node.attrs as { label?: string }).label ?? String(id ?? '');
      return [
        'span',
        { class: (options.HTMLAttributes as { class?: string }).class ?? 'sp3-mention', 'data-mention-user-id': String(id ?? '') },
        `@${label}`,
      ];
    },
  });
}
