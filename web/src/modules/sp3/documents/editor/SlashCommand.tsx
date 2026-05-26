import { Extension, type Editor } from '@tiptap/core';
import Suggestion from '@tiptap/suggestion';
import { ReactRenderer } from '@tiptap/react';
import tippy, { type Instance as TippyInstance } from 'tippy.js';
import { forwardRef, Fragment, useEffect, useImperativeHandle, useState, type ReactElement } from 'react';
import {
  Heading1, Heading2, Heading3, List, ListOrdered, CheckSquare,
  Quote, Code, Minus, Table as TableIcon, Image as ImageIcon, Workflow, Pencil, Network, FileText,
  Columns2, Columns3, Columns4,
  type LucideIcon,
} from 'lucide-react';
import { toast } from 'sonner';
import { pickImageFile, uploadAndInsert } from './imageUpload';
import { uploadPDF } from '@/api/sp3-pdf';
import { ApiError } from '@/api/types';
import { TableSizePicker } from './TableSizePicker';

interface SlashItem {
  title: string;
  keywords: string[];
  icon: LucideIcon;
  command?: (editor: Editor) => void;
  /** When set, selecting this item swaps the menu to a custom picker UI.
   *  The picker takes care of inserting content + calling onDone to dismiss. */
  picker?: (props: { editor: Editor; range: { from: number; to: number }; onDone: () => void }) => ReactElement;
  separator?: boolean;  // render horizontal divider ABOVE this item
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
  {
    title: 'Table',
    keywords: ['table', 'tabel'],
    icon: TableIcon,
    picker: ({ editor, range, onDone }) => (
      <TableSizePicker
        onPick={(rows, cols) => {
          editor.chain().focus().deleteRange(range).insertTable({ rows, cols, withHeaderRow: false }).run();
          onDone();
        }}
        onCancel={onDone}
      />
    ),
  },
  { title: 'Image',         keywords: ['img', 'gambar', 'upload'], icon: ImageIcon, command: async (e) => {
    const file = await pickImageFile();
    if (file) await uploadAndInsert(e, file);
  } },
  { title: 'Mermaid', keywords: ['diagram', 'flowchart', 'mermaid'], icon: Workflow, separator: true, command: async (editor) => {
    try {
      const { default: driver } = await import('./diagram/drivers/mermaid');
      editor.chain().focus().insertDiagram({ kind: driver.kind, source: driver.defaultSource }).run();
    } catch (err) {
      // eslint-disable-next-line no-console
      console.error('[diagram] gagal memuat driver mermaid', err);
    }
  } },
  { title: 'Excalidraw', keywords: ['diagram', 'draw', 'excalidraw', 'gambar'], icon: Pencil, command: async (editor) => {
    try {
      const { default: driver } = await import('./diagram/drivers/excalidraw');
      editor.chain().focus().insertDiagram({ kind: driver.kind, source: driver.defaultSource }).run();
    } catch (err) {
      // eslint-disable-next-line no-console
      console.error('[diagram] gagal memuat driver excalidraw', err);
    }
  } },
  { title: 'Drawio', keywords: ['diagram', 'drawio', 'diagrams.net', 'mxgraph'], icon: Network, command: async (editor) => {
    try {
      const { default: driver } = await import('./diagram/drivers/drawio');
      editor.chain().focus().insertDiagram({ kind: driver.kind, source: driver.defaultSource }).run();
    } catch (err) {
      // eslint-disable-next-line no-console
      console.error('[diagram] gagal memuat driver drawio', err);
    }
  } },
  { title: '2 columns', keywords: ['column', 'col', 'layout', '2col', 'kolom'], icon: Columns2,
    separator: true,
    command: (e) => e.chain().focus().insertColumns(2).run() },
  { title: '3 columns', keywords: ['column', 'col', 'layout', '3col', 'kolom'], icon: Columns3,
    command: (e) => e.chain().focus().insertColumns(3).run() },
  { title: '4 columns', keywords: ['column', 'col', 'layout', '4col', 'kolom'], icon: Columns4,
    command: (e) => e.chain().focus().insertColumns(4).run() },
  { title: 'Embed PDF', keywords: ['pdf', 'embed', 'upload', 'dokumen', 'sop'], icon: FileText, command: async (editor) => {
    // Picker → upload → insert PDFNode at cursor.
    const input = document.createElement('input');
    input.type = 'file';
    input.accept = 'application/pdf';
    input.style.display = 'none';
    document.body.appendChild(input);
    input.click();
    const file: File | null = await new Promise((resolve) => {
      input.onchange = () => {
        resolve(input.files?.[0] ?? null);
        input.remove();
      };
    });
    if (!file) return;
    const t = toast.loading(`Mengunggah ${file.name}…`);
    try {
      const up = await uploadPDF(file);
      editor.chain().focus().insertPDF({ src: up.filename, originalName: up.original_name }).run();
      toast.success('PDF tertanam', { id: t });
    } catch (err) {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal mengunggah PDF';
      toast.error(msg, { id: t });
    }
  } },
];

interface SlashListRef {
  onKeyDown: (event: KeyboardEvent) => boolean;
}

interface SlashListProps {
  items: SlashItem[];
  command: (item: SlashItem) => void;
  editor: Editor;
  range: { from: number; to: number };
}

const SlashList = forwardRef<SlashListRef, SlashListProps>(({ items, command, editor, range }, ref) => {
  const [selected, setSelected] = useState(0);
  const [pickerItem, setPickerItem] = useState<SlashItem | null>(null);

  useEffect(() => { setSelected(0); setPickerItem(null); }, [items]);

  const selectItem = (item: SlashItem) => {
    if (item.picker) {
      setPickerItem(item);
      return;
    }
    command(item);
  };

  useImperativeHandle(ref, () => ({
    onKeyDown: (event) => {
      if (pickerItem) return false; // picker owns keys (its own Escape handler)
      if (event.key === 'ArrowDown') {
        setSelected((s) => (s + 1) % items.length);
        return true;
      }
      if (event.key === 'ArrowUp') {
        setSelected((s) => (s + items.length - 1) % items.length);
        return true;
      }
      if (event.key === 'Enter') {
        if (items[selected]) selectItem(items[selected]);
        return true;
      }
      return false;
    },
  }), [items, selected, command, pickerItem]);

  if (pickerItem && pickerItem.picker) {
    return (
      <div className="bg-popover text-popover-foreground border border-border rounded-md shadow-lg overflow-hidden">
        {pickerItem.picker({
          editor,
          range,
          onDone: () => setPickerItem(null),
        })}
      </div>
    );
  }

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
          <Fragment key={it.title}>
            {it.separator && <div className="border-t border-border my-1" role="separator" />}
            <button
              type="button"
              onClick={() => selectItem(it)}
              className={`w-full flex items-center gap-2 px-3 py-2 text-sm text-left ${
                idx === selected ? 'bg-accent text-accent-foreground' : 'hover:bg-muted'
              }`}
            >
              <Icon className="w-4 h-4 shrink-0" />
              <span>{it.title}</span>
            </button>
          </Fragment>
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
          if (props.picker) {
            // Picker items handle their own range deletion + content insertion.
            // We do nothing here so the popup stays open until picker calls onDone.
            return;
          }
          editor.chain().focus().deleteRange(range).run();
          props.command?.(editor);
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
                  editor: props.editor,
                  range: props.range,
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
                // Disable auto-reposition so the picker grid doesn't shift
                // under the cursor when its container resizes during hover.
                popperOptions: {
                  modifiers: [
                    { name: 'flip', enabled: false },
                    { name: 'preventOverflow', enabled: false },
                  ],
                },
              });
            },
            onUpdate: (props) => {
              component?.updateProps({
                items: props.items as SlashItem[],
                command: (item: SlashItem) => props.command(item),
                editor: props.editor,
                range: props.range,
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
