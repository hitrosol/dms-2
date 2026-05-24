import { useQuery } from '@tanstack/react-query';
import { useEditor, EditorContent } from '@tiptap/react';
import { publishedExtensions } from './extensions';
import { Badge } from '@/ui/badge';
import { getPublishedDocument } from '@/api/sp3-document';
import { ApiError } from '@/api/types';

interface Props {
  docId: number;
}

export function PublishedView({ docId }: Props) {
  const q = useQuery({
    queryKey: ['sp3-published', docId],
    queryFn: () => getPublishedDocument(docId),
    retry: false,
  });

  const editor = useEditor(
    {
      extensions: publishedExtensions,
      editable: false,
      immediatelyRender: false,
      content: (q.data?.content_json as object | undefined) ?? null,
    },
    [q.data?.content_json],
  );

  if (q.isLoading) {
    return <div className="p-8 text-center text-muted-foreground">Memuat…</div>;
  }
  if (q.isError) {
    const isNotFound = q.error instanceof ApiError && q.error.status === 404;
    if (isNotFound) {
      return (
        <div className="p-12 text-center">
          <h2 className="text-lg font-semibold">Dokumen belum dipublikasikan</h2>
          <p className="text-sm text-muted-foreground mt-2">
            Versi resmi dokumen ini belum tersedia. Hubungi pemilik dokumen untuk konfirmasi status.
          </p>
        </div>
      );
    }
    return <div className="p-8 text-center text-destructive">Gagal memuat dokumen.</div>;
  }

  const s = q.data!;
  return (
    <div className="space-y-4">
      <Badge variant="outline">
        Versi disetujui • {new Date(s.taken_at).toLocaleDateString()}
        {s.label ? ` • ${s.label}` : ''}
      </Badge>
      <div className="prose prose-sm max-w-none">
        <EditorContent editor={editor} />
      </div>
    </div>
  );
}
