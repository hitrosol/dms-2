import { useEffect, useState } from 'react';
import type { Editor } from '@tiptap/core';
import { Button } from '@/ui/button';
import { MessageSquarePlus } from 'lucide-react';

interface Props {
  editor: Editor | null;
  /** Called with the new comment_id and selected quote text when user clicks. */
  onCreate: (anchorId: string, anchorQuote: string) => void;
}

export function AddCommentButton({ editor, onCreate }: Props) {
  const [pos, setPos] = useState<{ top: number; left: number } | null>(null);

  useEffect(() => {
    if (!editor) return;
    const update = () => {
      const { from, to, empty } = editor.state.selection;
      if (empty || !editor.isEditable) { setPos(null); return; }
      const start = editor.view.coordsAtPos(from);
      const end = editor.view.coordsAtPos(to);
      const container = editor.view.dom.getBoundingClientRect();
      const left = (start.left + end.left) / 2 - container.left;
      const top = start.top - container.top - 36;
      setPos({ top, left });
    };
    editor.on('selectionUpdate', update);
    editor.on('blur', () => setPos(null));
    return () => {
      editor.off('selectionUpdate', update);
    };
  }, [editor]);

  if (!editor || !pos) return null;

  const handleClick = () => {
    const { from, to } = editor.state.selection;
    if (from === to) return;
    const anchorId = crypto.randomUUID();
    const quote = editor.state.doc.textBetween(from, to, ' ').slice(0, 200);
    editor.chain().focus().setMark('comment', { id: anchorId, resolved: false }).run();
    onCreate(anchorId, quote);
    setPos(null);
  };

  return (
    <div
      className="absolute z-20 pointer-events-auto"
      style={{ top: pos.top, left: pos.left, transform: 'translateX(-50%)' }}
    >
      <Button
        size="sm" variant="secondary"
        onClick={handleClick}
        className="h-7 shadow"
      >
        <MessageSquarePlus className="h-3.5 w-3.5 mr-1" />
        Komentar
      </Button>
    </div>
  );
}
