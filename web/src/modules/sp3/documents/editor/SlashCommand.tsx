import { Extension, type Editor } from '@tiptap/core';
import Suggestion from '@tiptap/suggestion';
import { ReactRenderer } from '@tiptap/react';
import tippy, { type Instance as TippyInstance } from 'tippy.js';
import { forwardRef, useEffect, useImperativeHandle, useState } from 'react';
import {
  Heading1, Heading2, Heading3, List, ListOrdered, CheckSquare,
  Quote, Code, Minus, Table as TableIcon, Image as ImageIcon, Workflow, type LucideIcon,
} from 'lucide-react';
import { pickImageFile, uploadAndInsert } from './imageUpload';
import { availableKinds, loadDriver } from './diagram/registry';
import { DiagramKindPicker, type PickerEntry } from './diagram/DiagramKindPicker';
import type { DiagramKind } from './diagram/types';

interface SlashItem {
  title: string;
  keywords: string[];
  icon: LucideIcon;
  command: (editor: Editor) => void;
}

const items: SlashItem[] = [
  { title: 'Heading 1',     keywords: ['h1'],          icon: Heading1,    command: (e) => e.chain().focus().toggleHeading({ level: 1 }).run() },
  { title: 'Heading 2',     keywords: ['h2'],          icon: Heading2,    command: (e) => e.chain().focus().toggleHeading({ level: 2 }).run() },
  { title: 'Heading 3',     keywords: ['h3'],          icon: Heading3,    command: (e) => e.chain().focus().toggleHeading({ level: 3 }).run() },
  { title: 'Bulleted list', keywords: ['ul', 'bullet'], icon: List,        command: (e) => e.chain().focus().toggleBulletList().run() },
  { title: 'Numbered list', keywords: ['ol', 'number'], icon: ListOrdered, command: (e) => e.chain().focus().toggleOrderedList().run() },
  { title: 'Task list',     keywords: ['todo', 'task'], icon: CheckSquare, command: (e) => e.chain().focus().toggleTaskList().run() },
  { title: 'Quote',         keywords: ['blockquote'],   icon: Quote,       command: (e) => e.chain().focus().toggleBlockquote().run() },
  { title: 'Code block',    keywords: ['code', 'pre'],  icon: Code,        command: (e) => e.chain().focus().toggleCodeBlock().run() },
  { title: 'Divider',       keywords: ['hr', 'rule'],   icon: Minus,       command: (e) => e.chain().focus().setHorizontalRule().run() },
  { title: 'Table 3×3', keywords: ['table'],       icon: TableIcon,   command: (e) => e.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run() },
  { title: 'Image',         keywords: ['img', 'gambar', 'upload'], icon: ImageIcon, command: async (e) => {
    const file = await pickImageFile();
    if (file) await uploadAndInsert(e, file);
  } },
  { title: 'Diagram', keywords: ['mermaid', 'flowchart', 'diagram'], icon: Workflow, command: async (editor) => {
    const kinds = availableKinds();
    if (kinds.length === 0) return;
    if (kinds.length === 1) {
      // Single-driver shortcut (Phase 1 behavior preserved if Excalidraw ever removed).
      try {
        const d = await loadDriver(kinds[0]);
        editor.chain().focus().insertDiagram({ kind: d.kind, source: d.defaultSource }).run();
      } catch (err) {
        // eslint-disable-next-line no-console
        console.error('[diagram] gagal memuat driver', err);
      }
      return;
    }
    // Multiple drivers: pre-load metadata + show picker.
    // Use allSettled so a single failed driver doesn't block the picker entirely.
    const results = await Promise.allSettled(kinds.map((k) => loadDriver(k)));
    const entries: PickerEntry[] = results
      .filter((r): r is PromiseFulfilledResult<Awaited<ReturnType<typeof loadDriver>>> => r.status === 'fulfilled')
      .map((r) => ({
        kind: r.value.kind, label: r.value.label, iconName: r.value.iconName, defaultSource: r.value.defaultSource,
      }));
    results.filter((r) => r.status === 'rejected').forEach((r) => {
      // eslint-disable-next-line no-console
      console.error('[diagram] driver gagal dimuat', (r as PromiseRejectedResult).reason);
    });
    if (entries.length === 0) {
      // eslint-disable-next-line no-console
      console.error('[diagram] tidak ada driver tersedia');
      return;
    }

    // Mount picker via tippy at caret position with Esc + outside-click handlers.
    const { from } = editor.state.selection;
    const coords = editor.view.coordsAtPos(from);
    let popupInstance: TippyInstance | null = null;
    let renderer: ReactRenderer | null = null;
    const close = () => {
      document.removeEventListener('mousedown', onOutside, true);
      document.removeEventListener('keydown', onEsc, true);
      popupInstance?.destroy();
      renderer?.destroy();
      popupInstance = null;
      renderer = null;
    };
    const onOutside = (e: MouseEvent) => {
      const popper = popupInstance?.popper;
      if (popper && !popper.contains(e.target as Node)) close();
    };
    const onEsc = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        close();
      }
    };
    renderer = new ReactRenderer(DiagramKindPicker, {
      props: {
        drivers: entries,
        onPick: (kind: DiagramKind, source: string) => {
          editor.chain().focus().insertDiagram({ kind, source }).run();
          close();
        },
        onClose: close,
      },
      editor,
    });
    popupInstance = tippy(document.body, {
      getReferenceClientRect: () => new DOMRect(coords.left, coords.top, 0, 0),
      appendTo: () => document.body,
      content: renderer.element,
      showOnCreate: true,
      interactive: true,
      trigger: 'manual',
      placement: 'bottom-start',
    });
    // Attach handlers AFTER popup is up.
    setTimeout(() => {
      document.addEventListener('mousedown', onOutside, true);
      document.addEventListener('keydown', onEsc, true);
    }, 0);
  } },
];

interface SlashListRef {
  onKeyDown: (event: KeyboardEvent) => boolean;
}

interface SlashListProps {
  items: SlashItem[];
  command: (item: SlashItem) => void;
}

const SlashList = forwardRef<SlashListRef, SlashListProps>(({ items, command }, ref) => {
  const [selected, setSelected] = useState(0);

  useEffect(() => setSelected(0), [items]);

  useImperativeHandle(ref, () => ({
    onKeyDown: (event) => {
      if (event.key === 'ArrowDown') {
        setSelected((s) => (s + 1) % items.length);
        return true;
      }
      if (event.key === 'ArrowUp') {
        setSelected((s) => (s + items.length - 1) % items.length);
        return true;
      }
      if (event.key === 'Enter') {
        if (items[selected]) command(items[selected]);
        return true;
      }
      return false;
    },
  }), [items, selected, command]);

  if (items.length === 0) {
    return (
      <div className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg p-2 text-xs text-muted-foreground">
        Tidak ada perintah cocok
      </div>
    );
  }

  return (
    <div className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg overflow-hidden min-w-[220px] max-h-72 overflow-y-auto">
      {items.map((it, idx) => {
        const Icon = it.icon;
        return (
          <button
            key={it.title}
            onClick={() => command(it)}
            className={`w-full flex items-center gap-2 px-3 py-2 text-sm text-left ${
              idx === selected ? 'bg-accent text-accent-foreground' : 'hover:bg-muted'
            }`}
          >
            <Icon className="w-4 h-4 shrink-0" />
            <span>{it.title}</span>
          </button>
        );
      })}
    </div>
  );
});
SlashList.displayName = 'SlashList';

export const SlashCommand = Extension.create({
  name: 'slashCommand',

  addOptions() {
    return {
      suggestion: {
        char: '/',
        command: ({ editor, range, props }: { editor: Editor; range: { from: number; to: number }; props: SlashItem }) => {
          editor.chain().focus().deleteRange(range).run();
          props.command(editor);
        },
      },
    };
  },

  addProseMirrorPlugins() {
    return [
      Suggestion({
        editor: this.editor,
        ...this.options.suggestion,
        items: ({ query }: { query: string }) => {
          const q = query.toLowerCase();
          return items.filter((it) =>
            it.title.toLowerCase().includes(q) ||
            it.keywords.some((k) => k.includes(q)),
          );
        },
        render: () => {
          let component: ReactRenderer<SlashListRef, SlashListProps> | null = null;
          let popup: TippyInstance | null = null;

          return {
            onStart: (props) => {
              component = new ReactRenderer(SlashList, {
                props: {
                  items: props.items as SlashItem[],
                  command: (item: SlashItem) => props.command(item),
                },
                editor: props.editor,
              });
              popup = tippy(document.body, {
                getReferenceClientRect: () => props.clientRect?.() ?? new DOMRect(),
                appendTo: () => document.body,
                content: component.element,
                showOnCreate: true,
                interactive: true,
                trigger: 'manual',
                placement: 'bottom-start',
              });
            },
            onUpdate: (props) => {
              component?.updateProps({
                items: props.items as SlashItem[],
                command: (item: SlashItem) => props.command(item),
              });
              popup?.setProps({
                getReferenceClientRect: () => props.clientRect?.() ?? new DOMRect(),
              });
            },
            onKeyDown: (props) => {
              if (props.event.key === 'Escape') {
                popup?.hide();
                return true;
              }
              return component?.ref?.onKeyDown(props.event) ?? false;
            },
            onExit: () => {
              popup?.destroy();
              component?.destroy();
              popup = null;
              component = null;
            },
          };
        },
      }),
    ];
  },
});
