import { BubbleMenu, type Editor } from '@tiptap/react';
import { Bold, Italic, Strikethrough, Code as CodeIcon, Heading1, Heading2, List } from 'lucide-react';
import { cn } from '@/lib/utils';

interface Props {
  editor: Editor | null;
}

export function BubbleToolbar({ editor }: Props) {
  if (!editor) return null;

  const btn = (active: boolean) =>
    cn(
      'h-7 w-7 flex items-center justify-center rounded-sm transition-colors',
      active ? 'bg-accent text-accent-foreground' : 'hover:bg-muted',
    );

  return (
    <BubbleMenu
      editor={editor}
      tippyOptions={{ duration: 100 }}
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
    </BubbleMenu>
  );
}
