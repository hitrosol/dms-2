import { useQuery } from '@tanstack/react-query';
import { useEditor, EditorContent } from '@tiptap/react';
import { editorExtensions } from './extensions';
import { Skeleton } from '@/ui/skeleton';
import { getSnapshot } from '@/api/sp3-document';

interface Props {
  docId: number;
  snapshotId: number;
}

export function SnapshotPreview({ docId, snapshotId }: Props) {
  const q = useQuery({
    queryKey: ['sp3-snapshot', docId, snapshotId],
    queryFn: () => getSnapshot(docId, snapshotId),
  });

  const editor = useEditor(
    {
      extensions: editorExtensions,
      editable: false,
      immediatelyRender: false,
      content: (q.data?.content_json as object | undefined) ?? null,
    },
    [q.data?.content_json],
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
