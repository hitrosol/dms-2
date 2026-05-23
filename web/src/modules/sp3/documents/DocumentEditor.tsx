import { useEffect, useState } from 'react';
import { useParams, Link, useNavigate } from 'react-router-dom';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { ChevronLeft, MoreHorizontal, Trash2, History, Save } from 'lucide-react';
import { toast } from 'sonner';
import { fetchDocument, updateDocument, deleteDocument } from '@/api/sp3-document';
import { ApiError } from '@/api/types';
import { useAuth } from '@/app/auth/AuthContext';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Input } from '@/ui/input';
import { Button } from '@/ui/button';
import { Badge } from '@/ui/badge';
import { Skeleton } from '@/ui/skeleton';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
  DropdownMenuSeparator,
} from '@/ui/dropdown-menu';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { RevisionDrawer } from './RevisionDrawer';
import { EditorChrome } from './editor/EditorChrome';
import { SaveStatusPill } from './editor/SaveStatusPill';
import { useAutosave } from './hooks/useAutosave';
import { useResolvedRoles, canRead, canWrite, canDelete } from './hooks/useResolvedRoles';

const TYPE_LABEL: Record<string, string> = {
  kebijakan: 'Kebijakan',
  sop: 'SOP',
  juknis: 'Juknis',
};

export function DocumentEditor() {
  const { id, docId } = useParams<{ id: string; docId: string }>();
  const workspaceId = Number(id);
  const documentId = Number(docId);
  const nav = useNavigate();
  const qc = useQueryClient();
  const { user } = useAuth();

  const rolesQuery = useResolvedRoles(workspaceId, user?.id);
  const roles = rolesQuery.data?.roles;
  const editable = canWrite(roles);
  const allowedView = canRead(roles);

  const docQuery = useQuery({
    queryKey: ['sp3-document', documentId],
    queryFn: () => fetchDocument(documentId),
    enabled: !Number.isNaN(documentId) && allowedView,
  });

  const [title, setTitle] = useState('');
  const [content, setContent] = useState<unknown>({});
  const [titleDirty, setTitleDirty] = useState(false);
  const [pendingDelete, setPendingDelete] = useState(false);
  const [revisionOpen, setRevisionOpen] = useState(false);

  // Seed local state when doc loads.
  useEffect(() => {
    if (docQuery.data) {
      setTitle(docQuery.data.title);
      setContent(docQuery.data.working_content ?? {});
      setTitleDirty(false);
    }
  }, [docQuery.data]);

  const { saveStatus, forceManualSave, saveExplicit } = useAutosave({
    documentId,
    content,
    debounceMs: 5000,
    enabled: editable,
    onError: (err) =>
      toast.error('Gagal autosave: ' + (err instanceof ApiError ? err.body.message : 'error tidak diketahui')),
  });

  // Persist title on blur if changed.
  const titleMut = useMutation({
    mutationFn: (newTitle: string) => updateDocument(documentId, { title: newTitle }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sp3-document', documentId] });
      qc.invalidateQueries({ queryKey: ['sp3-documents', workspaceId] });
      setTitleDirty(false);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menyimpan judul';
      toast.error(msg);
    },
  });

  const deleteMut = useMutation({
    mutationFn: () => deleteDocument(documentId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sp3-documents', workspaceId] });
      toast.success('Dokumen dihapus');
      nav(`/sp3/workspaces/${workspaceId}`);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menghapus';
      toast.error(msg);
    },
  });

  if (rolesQuery.isLoading || docQuery.isLoading) {
    return (
      <PageContainer>
        <Skeleton className="h-6 w-40" />
        <Skeleton className="h-8 w-3/4" />
        <Skeleton className="h-64 w-full" />
      </PageContainer>
    );
  }

  if (!allowedView) {
    return (
      <PageContainer>
        <Link to={`/sp3/workspaces/${workspaceId}`} className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
          <ChevronLeft className="w-4 h-4" /> Workspace
        </Link>
        <p className="text-sm text-destructive mt-4">Tidak memiliki akses ke dokumen ini.</p>
      </PageContainer>
    );
  }

  if (docQuery.error || !docQuery.data) {
    return (
      <PageContainer>
        <p className="text-sm text-destructive">Dokumen tidak ditemukan.</p>
      </PageContainer>
    );
  }

  const doc = docQuery.data;
  const allowDelete = canDelete(roles, doc.created_by, user?.id);

  return (
    <PageContainer>
      <div className="flex items-center justify-between gap-3">
        <Link to={`/sp3/workspaces/${workspaceId}`} className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
          <ChevronLeft className="w-4 h-4" /> Workspace
        </Link>
        <div className="flex items-center gap-2">
          <SaveStatusPill status={saveStatus} />
          {editable && (
            <Button
              size="sm"
              variant="outline"
              onClick={() =>
                forceManualSave().catch((err) =>
                  toast.error('Gagal menyimpan: ' + (err instanceof ApiError ? err.body.message : 'error')),
                )
              }
            >
              <Save className="w-3.5 h-3.5 mr-1.5" /> Simpan
            </Button>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button size="icon" variant="ghost" aria-label="Opsi dokumen">
                <MoreHorizontal className="w-4 h-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-48">
              <DropdownMenuItem onClick={() => setRevisionOpen(true)}>
                <History className="w-4 h-4 mr-2" /> Riwayat Revisi
              </DropdownMenuItem>
              {allowDelete && (
                <>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    onClick={() => setPendingDelete(true)}
                    className="text-destructive focus:text-destructive"
                  >
                    <Trash2 className="w-4 h-4 mr-2" /> Hapus
                  </DropdownMenuItem>
                </>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>

      <Card className="p-6">
        <div className="flex items-center gap-2 mb-1">
          <Badge variant="outline" className="capitalize">{TYPE_LABEL[doc.type] ?? doc.type}</Badge>
          <span className="text-xs text-muted-foreground font-mono">
            {doc.document_number ?? 'Draft'}
          </span>
        </div>
        <Input
          value={title}
          onChange={(e) => { setTitle(e.target.value); setTitleDirty(true); }}
          onBlur={() => { if (titleDirty && title.trim()) titleMut.mutate(title); }}
          disabled={!editable}
          aria-label="Judul dokumen"
          className="text-2xl font-semibold border-0 px-0 focus-visible:ring-0 shadow-none mb-4"
          placeholder="Judul dokumen..."
        />
        <EditorChrome
          content={content as object}
          onChange={(json) => setContent(json)}
          editable={editable}
          onAfterImageInsert={(json) => saveExplicit(json)}
        />
      </Card>

      <ConfirmDialog
        open={pendingDelete}
        onOpenChange={setPendingDelete}
        title="Hapus dokumen?"
        description={`Dokumen "${doc.title}" akan dipindah ke arsip. Tidak ditampilkan di list, tapi data tersimpan.`}
        destructive
        confirmLabel="Hapus"
        loading={deleteMut.isPending}
        onConfirm={() => deleteMut.mutate()}
      />

      <RevisionDrawer
        documentId={documentId}
        open={revisionOpen}
        onOpenChange={setRevisionOpen}
      />
    </PageContainer>
  );
}

