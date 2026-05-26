// web/src/modules/sp3/documents/comments/MentionSuggestion.tsx
import { ReactRenderer } from '@tiptap/react';
import type { SuggestionProps, SuggestionKeyDownProps } from '@tiptap/suggestion';
import tippy, { type Instance as TippyInstance } from 'tippy.js';
import { forwardRef, useEffect, useImperativeHandle, useState } from 'react';
import { listMentionable, type MentionableUser } from '@/api/sp3-mentionable';

interface ListProps {
  items: MentionableUser[];
  command: (attrs: { user_id: number; label: string }) => void;
}

export interface SuggestionListHandle {
  onKeyDown: (e: KeyboardEvent) => boolean;
}

const SuggestionList = forwardRef<SuggestionListHandle, ListProps>(({ items, command }, ref) => {
  const [idx, setIdx] = useState(0);
  useEffect(() => { setIdx(0); }, [items]);

  useImperativeHandle(ref, () => ({
    onKeyDown(e: KeyboardEvent): boolean {
      if (e.key === 'ArrowDown') {
        setIdx((i) => (i + 1) % Math.max(items.length, 1));
        return true;
      }
      if (e.key === 'ArrowUp') {
        setIdx((i) => (i - 1 + Math.max(items.length, 1)) % Math.max(items.length, 1));
        return true;
      }
      if (e.key === 'Enter' || e.key === 'Tab') {
        const it = items[idx];
        if (it) command({ user_id: it.user_id, label: it.username });
        return true;
      }
      return false;
    },
  }));

  return (
    <div className="rounded-md border bg-popover shadow-lg p-1 min-w-[200px] max-h-72 overflow-auto">
      {items.length === 0 ? (
        <div className="px-3 py-2 text-sm text-muted-foreground">Tidak ada hasil</div>
      ) : (
        items.map((u, i) => (
          <button
            key={u.user_id}
            type="button"
            onClick={() => command({ user_id: u.user_id, label: u.username })}
            className={
              'w-full text-left rounded-sm px-2 py-1 text-sm ' +
              (i === idx ? 'bg-accent' : 'hover:bg-accent/60')
            }
          >
            <div className="font-medium">{u.username}</div>
            {u.full_name && <div className="text-xs text-muted-foreground">{u.full_name}</div>}
          </button>
        ))
      )}
    </div>
  );
});
SuggestionList.displayName = 'MentionSuggestionList';

// makeMentionSuggestion builds the TipTap suggestion config. The
// workspaceIdProvider closure lets the same extension be re-used in both the
// document editor and the comment composer.
export function makeMentionSuggestion(workspaceIdProvider: () => number) {
  return {
    char: '@',
    items: async ({ query }: { query: string }) => {
      const wsId = workspaceIdProvider();
      if (!wsId) return [];
      try {
        return await listMentionable(wsId, query);
      } catch {
        return [];
      }
    },
    render: () => {
      let component: ReactRenderer<SuggestionListHandle, ListProps> | null = null;
      let popup: TippyInstance | null = null;
      return {
        onStart: (props: SuggestionProps<MentionableUser>) => {
          component = new ReactRenderer(SuggestionList, {
            props: {
              items: props.items,
              command: (a: { user_id: number; label: string }) => props.command({ user_id: a.user_id, label: a.label }),
            },
            editor: props.editor,
          });
          popup = tippy(document.body, {
            getReferenceClientRect: props.clientRect
              ? () => props.clientRect!() ?? new DOMRect()
              : null,
            appendTo: () => document.body,
            content: component.element,
            showOnCreate: true,
            interactive: true,
            trigger: 'manual',
            placement: 'bottom-start',
          });
        },
        onUpdate(props: SuggestionProps<MentionableUser>) {
          component?.updateProps({
            items: props.items,
            command: (a: { user_id: number; label: string }) => props.command({ user_id: a.user_id, label: a.label }),
          });
          if (props.clientRect) popup?.setProps({ getReferenceClientRect: props.clientRect as () => DOMRect });
        },
        onKeyDown(props: SuggestionKeyDownProps): boolean {
          if (props.event.key === 'Escape') {
            popup?.hide();
            return true;
          }
          return component?.ref?.onKeyDown(props.event) ?? false;
        },
        onExit() {
          popup?.destroy();
          component?.destroy();
          popup = null;
          component = null;
        },
      };
    },
  };
}
