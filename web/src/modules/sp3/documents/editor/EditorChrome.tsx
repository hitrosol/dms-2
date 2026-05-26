import { ReactNode, useCallback, useEffect, useRef, useState, type DragEvent, type ClipboardEvent } from 'react';
import { useEditor, EditorContent, type Editor, type JSONContent } from '@tiptap/react';
import { editorExtensions } from './extensions';
import { BubbleToolbar } from './BubbleToolbar';
import { TableHandles } from './TableHandles';
import { BlockDragHandle } from './BlockDragHandle';
import { uploadAndInsert, isAcceptableImage } from './imageUpload';
import { cn } from '@/lib/utils';

interface Props {
  content: JSONContent | object;          // TipTap JSON; empty object OK
  onChange?: (json: JSONContent) => void;
  editable?: boolean;
  className?: string;
  topSlot?: ReactNode;                    // toolbar / title above editor
  onEditorReady?: (editor: Editor) => void;
  /** Called immediately after an inline image is inserted, with the editor's
   *  current JSON. Used to bypass React state propagation and persist the
   *  upload right away — otherwise a quick refresh would drop the image. */
  onAfterImageInsert?: (json: JSONContent) => Promise<void> | void;
}

export function EditorChrome({
  content, onChange, editable = true, className, topSlot, onEditorReady,
  onAfterImageInsert,
}: Props) {
  const editorRef = useRef<Editor | null>(null);
  const [dragOver, setDragOver] = useState(false);

  // Keep callbacks fresh — useEditor captures closures at first render and
  // doesn't re-run, so inline functions on the parent would otherwise go
  // stale. Refs let onUpdate/handlers always invoke the latest version.
  const onChangeRef = useRef(onChange);
  const onAfterImageInsertRef = useRef(onAfterImageInsert);
  useEffect(() => { onChangeRef.current = onChange; }, [onChange]);
  useEffect(() => { onAfterImageInsertRef.current = onAfterImageInsert; }, [onAfterImageInsert]);

  // Tracks the last JSON the editor itself emitted, so we can distinguish
  // "the parent passed us back what we just typed" from "the parent is
  // seeding new content from outside" (e.g. document loaded from server).
  const lastEmittedRef = useRef<string>('');

  const editor = useEditor({
    extensions: editorExtensions,
    content: isEmpty(content) ? '' : (content as JSONContent),
    editable,
    immediatelyRender: false,
    onCreate: ({ editor }) => {
      editorRef.current = editor;
      lastEmittedRef.current = JSON.stringify(editor.getJSON());
      onEditorReady?.(editor);
    },
    onUpdate: ({ editor }) => {
      const json = editor.getJSON();
      lastEmittedRef.current = JSON.stringify(json);
      onChangeRef.current?.(json);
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

  // Sync external content changes (e.g., the document just finished loading
  // from the server) into the editor. We skip if the incoming JSON matches
  // what the editor itself last emitted, so the user's typing isn't
  // interrupted by a redundant setContent that would reset the cursor.
  useEffect(() => {
    if (!editor) return;
    if (isEmpty(content)) return;
    const incoming = JSON.stringify(content);
    if (incoming === lastEmittedRef.current) return;
    editor.commands.setContent(content as JSONContent, false);
    lastEmittedRef.current = incoming;
  }, [editor, content]);

  // Toggle editable on the live editor when the prop flips.
  useEffect(() => {
    if (!editor) return;
    if (editor.isEditable !== editable) editor.setEditable(editable);
  }, [editor, editable]);

  // Expose onAfterImageInsert to extensions (slash command) via editor.storage
  // so they can trigger an immediate save with editor.getJSON() right after
  // setImage() — bypassing React state batching.
  useEffect(() => {
    if (!editor) return;
    editor.storage.imageContext = {
      afterInsert: (json: JSONContent) => onAfterImageInsertRef.current?.(json),
    };
    return () => {
      if (editor.storage.imageContext) editor.storage.imageContext = undefined;
    };
  }, [editor]);

  // Move the caret to the drop position before inserting, so the image
  // lands where the user dropped it rather than at the previous selection.
  const handleDrop = useCallback((event: DragEvent<HTMLDivElement>) => {
    setDragOver(false);
    if (!editable) return;
    const ed = editorRef.current;
    if (!ed) return;
    const files = Array.from(event.dataTransfer?.files ?? []);
    const images = files.filter(isAcceptableImage);
    if (images.length === 0) return; // let ProseMirror handle non-image drops
    event.preventDefault();
    event.stopPropagation();
    const coords = { left: event.clientX, top: event.clientY };
    const pos = ed.view.posAtCoords(coords);
    if (pos) ed.commands.setTextSelection(pos.pos);
    void (async () => {
      for (const f of images) {
        await uploadAndInsert(ed, f);
      }
    })();
  }, [editable]);

  const handleDragOver = useCallback((event: DragEvent<HTMLDivElement>) => {
    if (!editable) return;
    if (!event.dataTransfer?.types?.includes('Files')) return;
    event.preventDefault();
    setDragOver(true);
  }, [editable]);

  const handleDragLeave = useCallback(() => setDragOver(false), []);

  const handlePaste = useCallback((event: ClipboardEvent<HTMLDivElement>) => {
    if (!editable) return;
    const ed = editorRef.current;
    if (!ed) return;
    const items = Array.from(event.clipboardData?.items ?? []);
    const fileItems = items.filter((it) => it.kind === 'file');
    if (fileItems.length === 0) return; // text paste, let ProseMirror handle
    const files = fileItems
      .map((it) => it.getAsFile())
      .filter((f): f is File => f !== null)
      .filter(isAcceptableImage);
    if (files.length === 0) return;
    event.preventDefault();
    void (async () => {
      for (const f of files) {
        await uploadAndInsert(ed, f);
      }
    })();
  }, [editable]);

  return (
    <div className={cn('flex flex-col gap-3', className)}>
      {topSlot}
      {editor && <BubbleToolbar editor={editor} />}
      {editor && <TableHandles editor={editor} />}
      {editor && <BlockDragHandle editor={editor} />}
      <div
        onDrop={handleDrop}
        onDragOver={handleDragOver}
        onDragLeave={handleDragLeave}
        onPaste={handlePaste}
        className={cn(
          'relative rounded-md transition-colors',
          dragOver && 'ring-2 ring-primary ring-offset-2 ring-offset-background bg-primary/5',
        )}
      >
        <EditorContent editor={editor} />
        {dragOver && (
          <div className="pointer-events-none absolute inset-0 flex items-center justify-center bg-background/60 backdrop-blur-[1px] rounded-md text-sm text-primary font-medium">
            Lepas untuk unggah gambar
          </div>
        )}
      </div>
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
