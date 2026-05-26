import { useCallback, useEffect, useRef, useState, type DragEvent, type ClipboardEvent, type ReactNode } from 'react';
import { useEditor, EditorContent, type Editor } from '@tiptap/react';
import type { Doc as YDoc } from 'yjs';
import type { HocuspocusProvider } from '@hocuspocus/provider';
import { collabExtensions } from './extensions';
import { BubbleToolbar } from './BubbleToolbar';
import { TableHandles } from './TableHandles';
import { BlockDragHandle } from './BlockDragHandle';
import { uploadAndInsert, isAcceptableImage } from './imageUpload';
import { useCollabDoc, type CollabStatus } from './useCollabDoc';
import { cn } from '@/lib/utils';

interface Props {
  docId: number;
  currentUser: { id: number; name: string };
  workspaceId: number;
  className?: string;
  topSlot?: ReactNode;
  /** Invoked when user clicks the Comment button in the selection bubble toolbar. */
  onAddComment?: () => void;
  onEditorReady?: (editor: Editor) => void;
  /** Status callback so parent can render its own connection indicator. */
  onCollabStatus?: (status: CollabStatus) => void;
  /** When true (workflow status ∈ {approved, archived}), forces editable=false regardless of collab mode. */
  lockedByStatus?: boolean;
}

export function EditorChromeCollab({ docId, currentUser, workspaceId, className, topSlot, onAddComment, onEditorReady, onCollabStatus, lockedByStatus }: Props) {
  const collab = useCollabDoc(docId);

  useEffect(() => {
    onCollabStatus?.(collab);
  }, [collab, onCollabStatus]);

  if (collab.status === 'loading') {
    return <div className="p-8 text-center text-muted-foreground">Memuat dokumen…</div>;
  }
  if (collab.status === 'denied') {
    return <div className="p-8 text-center text-destructive">Akses ditolak: {collab.reason}</div>;
  }

  return (
    <ReadyEditor
      doc={collab.doc}
      provider={collab.provider}
      editable={collab.mode === 'editor' && !lockedByStatus}
      currentUser={currentUser}
      workspaceId={workspaceId}
      className={className}
      topSlot={topSlot}
      onAddComment={onAddComment}
      onEditorReady={onEditorReady}
    />
  );
}

interface ReadyProps {
  doc: YDoc;
  provider: HocuspocusProvider;
  editable: boolean;
  currentUser: { id: number; name: string };
  workspaceId: number;
  className?: string;
  topSlot?: ReactNode;
  onAddComment?: () => void;
  onEditorReady?: (editor: Editor) => void;
}

function ReadyEditor({ doc, provider, editable, currentUser, workspaceId, className, topSlot, onAddComment, onEditorReady }: ReadyProps) {
  const editorRef = useRef<Editor | null>(null);
  const [dragOver, setDragOver] = useState(false);

  // Default cursor color — server-assigned color travels via awareness. For
  // the local user's own cursor, we set a stable purple here.
  const userColor = '#7c3aed';

  const editor = useEditor(
    {
      extensions: collabExtensions({
        doc,
        provider,
        user: { id: currentUser.id, name: currentUser.name, color: userColor },
        workspaceId,
      }),
      editable,
      immediatelyRender: false,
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
      onCreate: ({ editor }) => {
        editorRef.current = editor;
        onEditorReady?.(editor);
      },
    },
    [doc, provider],
  );

  useEffect(() => {
    if (!editor) return;
    if (editor.isEditable !== editable) editor.setEditable(editable);
  }, [editor, editable]);

  // Apply restore from SnapshotMenu — overwrites the live editor content with
  // the snapshot's TipTap JSON. The setContent transaction is picked up by the
  // y-prosemirror binding, serialized as a Yjs update, and broadcast to peers
  // through Hocuspocus. The op log records this as a normal append from the
  // restoring user — append-only audit preserved.
  useEffect(() => {
    if (!editor) return;
    const handler = (e: Event) => {
      if (!editable) return;
      const detail = (e as CustomEvent<{ contentJson: unknown }>).detail;
      if (!detail?.contentJson) return;
      editor.commands.setContent(detail.contentJson as object, true);
    };
    window.addEventListener('collab:restore', handler);
    return () => window.removeEventListener('collab:restore', handler);
  }, [editor, editable]);

  const handleDrop = useCallback((event: DragEvent<HTMLDivElement>) => {
    setDragOver(false);
    if (!editable) return;
    const ed = editorRef.current;
    if (!ed) return;
    const files = Array.from(event.dataTransfer?.files ?? []);
    const images = files.filter(isAcceptableImage);
    if (images.length === 0) return;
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
    if (fileItems.length === 0) return;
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
      {/* Mounted unconditionally so a TipTap/tippy unmount race on lock-flip
          (status → approved/archived) cannot trigger a removeChild crash.
          BubbleMenu.shouldShow already honors editor.isEditable. */}
      {editor && <BubbleToolbar editor={editor} onAddComment={onAddComment} />}
      {editor && <TableHandles editor={editor} />}
      {editor && <BlockDragHandle editor={editor} />}
      <div
        onDrop={editable ? handleDrop : undefined}
        onDragOver={editable ? handleDragOver : undefined}
        onDragLeave={editable ? handleDragLeave : undefined}
        onPaste={editable ? handlePaste : undefined}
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
