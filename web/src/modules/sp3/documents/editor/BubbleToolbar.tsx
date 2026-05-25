import { BubbleMenu, type Editor } from '@tiptap/react';
import {
  Bold, Italic, Strikethrough, Code as CodeIcon, Heading1, Heading2, List,
  Link as LinkIcon, Unlink,
  MessageSquarePlus,
  Rows3, Columns3, Trash2,
  ArrowUpToLine, ArrowDownToLine, ArrowLeftToLine, ArrowRightToLine,
} from 'lucide-react';
import { cn } from '@/lib/utils';

interface Props {
  editor: Editor | null;
  /** Optional handler invoked when the user clicks the "Comment" button.
   *  When omitted, the comment button is hidden. */
  onAddComment?: () => void;
}

export function BubbleToolbar({ editor, onAddComment }: Props) {
  if (!editor) return null;

  const btn = (active: boolean) =>
    cn(
      'h-7 w-7 flex items-center justify-center rounded-sm transition-colors',
      active ? 'bg-accent text-accent-foreground' : 'hover:bg-muted',
    );

  const promptLink = () => {
    const prev = editor.getAttributes('link').href as string | undefined;
    const url = window.prompt('URL (kosongkan untuk hapus link):', prev ?? 'https://');
    if (url === null) return; // cancel
    if (url.trim() === '') {
      editor.chain().focus().unsetLink().run();
      return;
    }
    editor.chain().focus().extendMarkRange('link').setLink({ href: url.trim() }).run();
  };

  return (
    <>
      {/* Default text-selection bubble — hidden when:
          - selection is empty
          - cursor is inside a table (table bubble takes over)
          - an image node is selected (image NodeView has its own toolbar) */}
      <BubbleMenu
        editor={editor}
        tippyOptions={{ duration: 100 }}
        shouldShow={({ editor, from, to }) => {
          if (!editor.isEditable) return false;
          if (from === to) return false;
          if (editor.isActive('table')) return false;
          if (editor.isActive('image')) return false;
          return true;
        }}
        className="bg-popover border border-border rounded-md shadow-md flex items-center gap-0.5 p-1"
      >
        <button onClick={() => editor.chain().focus().toggleBold().run()}
          className={btn(editor.isActive('bold'))} title="Bold (Ctrl+B)">
          <Bold className="w-3.5 h-3.5" />
        </button>
        <button onClick={() => editor.chain().focus().toggleItalic().run()}
          className={btn(editor.isActive('italic'))} title="Italic (Ctrl+I)">
          <Italic className="w-3.5 h-3.5" />
        </button>
        <button onClick={() => editor.chain().focus().toggleStrike().run()}
          className={btn(editor.isActive('strike'))} title="Strikethrough">
          <Strikethrough className="w-3.5 h-3.5" />
        </button>
        <button onClick={() => editor.chain().focus().toggleCode().run()}
          className={btn(editor.isActive('code'))} title="Inline code">
          <CodeIcon className="w-3.5 h-3.5" />
        </button>
        <button onClick={promptLink}
          className={btn(editor.isActive('link'))} title="Link">
          <LinkIcon className="w-3.5 h-3.5" />
        </button>
        {editor.isActive('link') && (
          <button onClick={() => editor.chain().focus().unsetLink().run()}
            className={btn(false)} title="Hapus link">
            <Unlink className="w-3.5 h-3.5" />
          </button>
        )}
        <div className="w-px h-5 bg-border mx-0.5" />
        <button onClick={() => editor.chain().focus().toggleHeading({ level: 1 }).run()}
          className={btn(editor.isActive('heading', { level: 1 }))} title="Heading 1">
          <Heading1 className="w-3.5 h-3.5" />
        </button>
        <button onClick={() => editor.chain().focus().toggleHeading({ level: 2 }).run()}
          className={btn(editor.isActive('heading', { level: 2 }))} title="Heading 2">
          <Heading2 className="w-3.5 h-3.5" />
        </button>
        <button onClick={() => editor.chain().focus().toggleBulletList().run()}
          className={btn(editor.isActive('bulletList'))} title="Bullet list">
          <List className="w-3.5 h-3.5" />
        </button>
        {onAddComment && (
          <>
            <div className="w-px h-5 bg-border mx-0.5" />
            <button onClick={onAddComment}
              className={btn(false)} title="Tambah komentar">
              <MessageSquarePlus className="w-3.5 h-3.5" />
            </button>
          </>
        )}
      </BubbleMenu>

      {/* Table-specific bubble — only when cursor is inside a table cell. */}
      <BubbleMenu
        editor={editor}
        pluginKey="tableBubble"
        tippyOptions={{ duration: 100, placement: 'top' }}
        shouldShow={({ editor }) => editor.isEditable && editor.isActive('table')}
        className="bg-popover border border-border rounded-md shadow-md flex items-center gap-0.5 p-1"
      >
        <button onClick={() => editor.chain().focus().addRowBefore().run()}
          className={btn(false)} title="Tambah baris di atas">
          <ArrowUpToLine className="w-3.5 h-3.5" />
        </button>
        <button onClick={() => editor.chain().focus().addRowAfter().run()}
          className={btn(false)} title="Tambah baris di bawah">
          <ArrowDownToLine className="w-3.5 h-3.5" />
        </button>
        <button onClick={() => editor.chain().focus().deleteRow().run()}
          className={btn(false)} title="Hapus baris">
          <Rows3 className="w-3.5 h-3.5" />
        </button>
        <div className="w-px h-5 bg-border mx-0.5" />
        <button onClick={() => editor.chain().focus().addColumnBefore().run()}
          className={btn(false)} title="Tambah kolom di kiri">
          <ArrowLeftToLine className="w-3.5 h-3.5" />
        </button>
        <button onClick={() => editor.chain().focus().addColumnAfter().run()}
          className={btn(false)} title="Tambah kolom di kanan">
          <ArrowRightToLine className="w-3.5 h-3.5" />
        </button>
        <button onClick={() => editor.chain().focus().deleteColumn().run()}
          className={btn(false)} title="Hapus kolom">
          <Columns3 className="w-3.5 h-3.5" />
        </button>
        <div className="w-px h-5 bg-border mx-0.5" />
        <button onClick={() => editor.chain().focus().deleteTable().run()}
          className={cn(btn(false), 'text-destructive')} title="Hapus tabel">
          <Trash2 className="w-3.5 h-3.5" />
        </button>
      </BubbleMenu>
    </>
  );
}
