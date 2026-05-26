import { useEditor, EditorContent } from '@tiptap/react';
import Document from '@tiptap/extension-document';
import Paragraph from '@tiptap/extension-paragraph';
import Text from '@tiptap/extension-text';
import HardBreak from '@tiptap/extension-hard-break';
import Placeholder from '@tiptap/extension-placeholder';
import { useEffect, useImperativeHandle, forwardRef } from 'react';
import { configureSP3Mention } from './MentionExtension';
import type { JsonDoc } from './types';
import { cn } from '@/lib/utils';

export interface CommentComposerHandle {
  takeJSON: () => JsonDoc;
  isEmpty: () => boolean;
  focus: () => void;
}

interface Props {
  initialJSON?: JsonDoc;
  placeholder?: string;
  workspaceId: number;
  /** Called when user submits via Cmd/Ctrl+Enter or external Submit button. */
  onSubmit: (doc: JsonDoc) => void;
  /** Optional cancel handler. Esc invokes this if defined. */
  onCancel?: () => void;
  autoFocus?: boolean;
  className?: string;
}

/**
 * CommentComposer is a tiny TipTap editor used for new comments, replies, and
 * edits. Extensions are intentionally minimal — paragraph + text + hardBreak +
 * mention — to keep the comment body simple. The Mention extension is shared
 * with the document editor so the suggestion UX is identical.
 */
export const CommentComposer = forwardRef<CommentComposerHandle, Props>(function CommentComposer(
  { initialJSON, placeholder = 'Tulis komentar… ketik @ untuk mention', workspaceId, onSubmit, onCancel, autoFocus, className },
  ref,
) {
  const editor = useEditor({
    extensions: [
      Document,
      Paragraph,
      Text,
      HardBreak,
      Placeholder.configure({ placeholder }),
      configureSP3Mention(() => workspaceId),
    ],
    content: initialJSON ?? { type: 'doc', content: [] },
    autofocus: autoFocus ? 'end' : false,
    editorProps: {
      attributes: {
        class: 'min-h-[60px] outline-none text-sm leading-relaxed prose-sm max-w-none',
      },
      handleKeyDown(_view, e) {
        if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
          submit();
          return true;
        }
        if (e.key === 'Escape' && onCancel) {
          onCancel();
          return true;
        }
        return false;
      },
    },
  });

  useImperativeHandle(ref, () => ({
    takeJSON() {
      const json = (editor?.getJSON() as JsonDoc) ?? { type: 'doc', content: [] };
      editor?.commands.clearContent();
      return json;
    },
    isEmpty() {
      return !editor || editor.isEmpty;
    },
    focus() {
      editor?.commands.focus('end');
    },
  }), [editor]);

  function submit() {
    if (!editor || editor.isEmpty) return;
    const json = editor.getJSON() as JsonDoc;
    editor.commands.clearContent();
    onSubmit(json);
  }

  useEffect(() => () => {
    editor?.destroy();
  }, [editor]);

  return (
    <div className={cn('border rounded-md p-2 bg-background', className)}>
      <EditorContent editor={editor} />
      <div className="flex items-center justify-end gap-2 mt-1.5">
        {onCancel && (
          <button type="button" onClick={onCancel} className="text-xs text-muted-foreground hover:text-foreground px-2 py-1">
            Batal
          </button>
        )}
        <button
          type="button"
          onClick={submit}
          disabled={!editor || editor.isEmpty}
          className="text-xs bg-primary text-primary-foreground rounded px-3 py-1 disabled:opacity-50"
        >
          Kirim
        </button>
      </div>
    </div>
  );
});
