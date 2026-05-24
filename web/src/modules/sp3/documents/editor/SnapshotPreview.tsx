import { useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useEditor, EditorContent } from '@tiptap/react';
import { editorExtensions } from './extensions';
import { Skeleton } from '@/ui/skeleton';
import { getSnapshotDiff } from '@/api/sp3-document';

interface Props {
  docId: number;
  snapshotId: number;
}

// Older snapshots (pre-tiptapSerializer fix) embed empty {type:"text", text:""}
// nodes which TipTap rejects. Strip them recursively so legacy data still
// renders cleanly.
function sanitizeContent(node: unknown): unknown {
  if (!node || typeof node !== 'object') return node;
  const n = node as Record<string, unknown>;
  if (n.type === 'text' && (typeof n.text !== 'string' || n.text.length === 0)) {
    return null;
  }
  if (Array.isArray(n.content)) {
    const cleaned = n.content.map(sanitizeContent).filter((c): c is object => c !== null);
    return { ...n, content: cleaned };
  }
  return n;
}

export function SnapshotPreview({ docId, snapshotId }: Props) {
  const q = useQuery({
    queryKey: ['sp3-snapshot-diff', docId, snapshotId],
    queryFn: () => getSnapshotDiff(docId, snapshotId),
  });

  // useMemo so the editor's [content] dep array gets a stable reference
  // across renders — otherwise sanitizeContent's spread returns a new object
  // each render and triggers an infinite re-create loop.
  const content = useMemo(
    () => (q.data?.content_json != null
      ? (sanitizeContent(q.data.content_json) as object | null)
      : null),
    [q.data?.content_json],
  );

  const editor = useEditor(
    {
      extensions: editorExtensions,
      editable: false,
      immediatelyRender: false,
      content,
    },
    [content],
  );

  if (q.isLoading) {
    return (
      <div className="space-y-3">
        <Skeleton className="h-6 w-1/2" />
        <Skeleton className="h-4 w-full" />
        <Skeleton className="h-4 w-5/6" />
        <Skeleton className="h-4 w-4/6" />
      </div>
    );
  }
  if (q.isError) {
    return <div className="text-sm text-destructive">Gagal memuat snapshot.</div>;
  }

  return (
    <div className="prose prose-sm max-w-none">
      <EditorContent editor={editor} />
    </div>
  );
}
