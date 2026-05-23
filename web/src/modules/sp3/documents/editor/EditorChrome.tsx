import { ReactNode } from 'react';
import { useEditor, EditorContent, type Editor, type JSONContent } from '@tiptap/react';
import { editorExtensions } from './extensions';
import { BubbleToolbar } from './BubbleToolbar';
import { cn } from '@/lib/utils';

interface Props {
  content: JSONContent | object;          // TipTap JSON; empty object OK
  onChange?: (json: JSONContent) => void;
  editable?: boolean;
  className?: string;
  topSlot?: ReactNode;                    // toolbar / title above editor
  onEditorReady?: (editor: Editor) => void;
}

export function EditorChrome({
  content, onChange, editable = true, className, topSlot, onEditorReady,
}: Props) {
  const editor = useEditor({
    extensions: editorExtensions,
    content: isEmpty(content) ? '' : (content as JSONContent),
    editable,
    immediatelyRender: false,  // avoid React 18 StrictMode double-mount bug
    onCreate: ({ editor }) => onEditorReady?.(editor),
    onUpdate: ({ editor }) => {
      if (onChange) onChange(editor.getJSON());
    },
    editorProps: {
      attributes: {
        class: cn(
          'prose prose-sm max-w-none focus:outline-none min-h-[60vh]',
          'prose-headings:font-semibold prose-headings:text-foreground',
          'prose-p:my-2 prose-li:my-0.5',
          editable ? '' : 'cursor-default',
        ),
      },
    },
  });

  return (
    <div className={cn('flex flex-col gap-3', className)}>
      {topSlot}
      {editor && editable && <BubbleToolbar editor={editor} />}
      <EditorContent editor={editor} />
    </div>
  );
}

function isEmpty(c: JSONContent | object): boolean {
  if (!c) return true;
  if (typeof c === 'object') {
    const keys = Object.keys(c);
    if (keys.length === 0) return true;
  }
  return false;
}
