import { useEffect, useState, useCallback } from 'react';
import type { Editor } from '@tiptap/core';
import { useParams, useNavigate, Link } from 'react-router-dom';
import { ChevronLeft, MoreHorizontal, Trash2 } from 'lucide-react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { fetchDocument, deleteDocument } from '@/api/sp3-document';
import { createComment } from '@/api/sp3-comment';
import { CommentsSheet } from './comments/CommentsSheet';
import { useCommentsSync } from './comments/useCommentsSync';
import { ApiError } from '@/api/types';
import { useAuth } from '@/app/auth/AuthContext';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Button } from '@/ui/button';
import { Badge } from '@/ui/badge';
import { Skeleton } from '@/ui/skeleton';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { EditorChromeCollab } from './editor/EditorChromeCollab';
import { PublishedView } from './editor/PublishedView';
import { PresencePeers } from './editor/PresencePeers';
import { CollabStatusPill } from './editor/CollabStatusPill';
import { SnapshotMenu } from './editor/SnapshotMenu';
import { useResolvedRoles, canRead, canWrite, canDelete } from './hooks/useResolvedRoles';
import type { CollabStatus } from './editor/useCollabDoc';

const TYPE_LABEL: Record<string, string> = {
  kebijakan: 'Kebijakan',
  sop: 'SOP',
  juknis: 'Juknis',
};

export function DocumentPageCollab() {
  const { id, docId } = useParams<{ id: string; docId: string }>();
  const workspaceId = Number(id);
  const documentId = Number(docId);
  const nav = useNavigate();
  const qc = useQueryClient();
  const { user } = useAuth();

  const rolesQuery = useResolvedRoles(workspaceId, user?.id);
  const roles = rolesQuery.data?.roles;
  const allowedView = canRead(roles);
  const writable = canWrite(roles);

  // User-biasa (read-only role only): the published-view path. Does NOT call
  // any collab/Yjs API. Falls back to the empty-state inside PublishedView.
  const isUserBiasa = roles !== undefined
    && !writable
    && !roles.some((r) => ['reviewer', 'approver'].includes(r));

  const docQuery = useQuery({
    queryKey: ['sp3-document', documentId],
    queryFn: () => fetchDocument(documentId),
    enabled: !Number.isNaN(documentId) && allowedView,
  });

  const [collabStatus, setCollabStatus] = useState<CollabStatus>({ status: 'loading' });
  const [pendingDelete, setPendingDelete] = useState(false);
  const [reloadKey, setReloadKey] = useState(0);
  const [editor, setEditor] = useState<Editor | null>(null);

  const awareness = collabStatus.status === 'ready' ? collabStatus.provider.awareness : null;
  const { notify } = useCommentsSync(awareness, documentId);

  const postComment = useMutation({
    mutationFn: (input: { anchor_id: string; anchor_quote: string; body: string }) =>
      createComment(documentId, input),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sp3-comments', documentId] });
      notify();
    },
  });

  // Triggered from the bubble toolbar's Comment button. Captures the current
  // selection, applies a comment mark with a fresh UUID, and posts the body
  // entered through a placeholder prompt. If the user cancels or types an
  // empty body, we roll back the mark we just applied.
  const handleAddComment = useCallback(() => {
    if (!editor) return;
    const { from, to } = editor.state.selection;
    if (from === to) return;
    const anchorId = crypto.randomUUID();
    const anchorQuote = editor.state.doc.textBetween(from, to, ' ').slice(0, 200);
    (editor as unknown as { chain: () => { focus: () => { setMark: (n: string, a: object) => { run: () => boolean } } } })
      .chain().focus().setMark('comment', { id: anchorId, resolved: false }).run();
    const body = window.prompt('Tulis komentar:');
    if (!body || !body.trim()) {
      (editor as unknown as { chain: () => { focus: () => { unsetMark: (n: string) => { run: () => boolean } } } })
        .chain().focus().unsetMark('comment').run();
      return;
    }
    postComment.mutate({ anchor_id: anchorId, anchor_quote: anchorQuote, body: body.trim() });
  }, [editor, postComment]);

  const isAnchorAlive = useCallback((anchorId: string) => {
    if (!editor) return true;
    let found = false;
    editor.state.doc.descendants((node) => {
      if (found) return false;
      node.marks.forEach((m) => {
        if (m.type.name === 'comment' && m.attrs.id === anchorId) found = true;
      });
      return !found;
    });
    return found;
  }, [editor]);

  const handleSelectAnchor = useCallback((anchorId: string) => {
    if (!editor) return;
    let pos: number | null = null;
    editor.state.doc.descendants((node, p) => {
      if (pos != null) return false;
      node.marks.forEach((m) => {
        if (m.type.name === 'comment' && m.attrs.id === anchorId) pos = p;
      });
      return pos == null;
    });
    if (pos != null) {
      editor.chain().focus().setTextSelection(pos).scrollIntoView().run();
    }
  }, [editor]);

  // SnapshotMenu fires a custom event on restore — force-reload the collab session.
  useEffect(() => {
    const handler = () => setReloadKey((k) => k + 1);
    window.addEventListener('collab:reload', handler);
    return () => window.removeEventListener('collab:reload', handler);
  }, []);

  const del = useMutation({
    mutationFn: () => deleteDocument(documentId),
    onSuccess: () => {
      toast.success('Dokumen diarsipkan');
      qc.invalidateQueries({ queryKey: ['sp3-documents-workspace', workspaceId] });
      nav(`/sp3/workspaces/${workspaceId}`);
    },
    onError: (err) => {
      if (err instanceof ApiError) toast.error(err.message);
      else toast.error('Gagal menghapus');
    },
  });

  // Loading / forbidden states ------------------------------------------------
  if (rolesQuery.isLoading) {
    return (
      <PageContainer>
        <Skeleton className="h-8 w-1/3 mb-4" />
        <Skeleton className="h-96 w-full" />
      </PageContainer>
    );
  }
  if (!allowedView) {
    return (
      <PageContainer>
        <div className="p-12 text-center">
          <h2 className="text-lg font-semibold">Akses ditolak</h2>
          <p className="text-sm text-muted-foreground mt-2">
            Anda bukan anggota workspace ini.
          </p>
          <Button asChild variant="link" className="mt-4">
            <Link to={`/sp3/workspaces/${workspaceId}`}>Kembali</Link>
          </Button>
        </div>
      </PageContainer>
    );
  }

  // User-biasa path -----------------------------------------------------------
  if (isUserBiasa) {
    return (
      <PageContainer>
        <header className="flex items-center justify-between gap-2 mb-4">
          <Link to={`/sp3/workspaces/${workspaceId}`} className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
            <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
          </Link>
        </header>
        <Card className="p-6">
          {docQuery.data && (
            <>
              <div className="mb-4 flex items-center gap-2">
                <Badge variant="outline">{TYPE_LABEL[docQuery.data.type] ?? docQuery.data.type}</Badge>
                <h1 className="text-2xl font-semibold">{docQuery.data.title}</h1>
              </div>
              <PublishedView docId={documentId} />
            </>
          )}
        </Card>
      </PageContainer>
    );
  }

  // Editor / live-viewer path -------------------------------------------------
  // Dedupe awareness states by user.id — the same user opening multiple tabs
  // broadcasts multiple awareness rows but should count as one person.
  const peerCount = (() => {
    if (collabStatus.status !== 'ready') return 0;
    const ids = new Set<number>();
    collabStatus.peers.forEach((state) => {
      const u = (state as { user?: { id?: number } }).user;
      if (u?.id != null) ids.add(u.id);
    });
    return ids.size;
  })();

  return (
    <PageContainer>
      <header className="flex items-center justify-between gap-2 mb-4">
        <Link to={`/sp3/workspaces/${workspaceId}`} className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
          <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
        </Link>
        <div className="flex items-center gap-2">
          {collabStatus.status === 'ready' && <PresencePeers peers={collabStatus.peers} />}
          <CollabStatusPill
            status={collabStatus.status}
            mode={collabStatus.status === 'ready' ? collabStatus.mode : undefined}
            peerCount={peerCount}
            reason={collabStatus.status === 'denied' ? collabStatus.reason : undefined}
          />
          <CommentsSheet
            docId={documentId}
            currentUserId={user?.id ?? 0}
            canWrite={writable}
            onSelectAnchor={handleSelectAnchor}
            isAnchorAlive={isAnchorAlive}
          />
          <SnapshotMenu docId={documentId} canWrite={writable} />
          {canDelete(roles, docQuery.data?.created_by, user?.id) && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="sm"><MoreHorizontal className="h-4 w-4" /></Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => setPendingDelete(true)} className="text-destructive">
                  <Trash2 className="h-4 w-4 mr-2" /> Arsipkan
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
      </header>

      <Card className="p-6">
        {docQuery.data && (
          <div className="mb-4 flex items-center gap-2">
            <Badge variant="outline">{TYPE_LABEL[docQuery.data.type] ?? docQuery.data.type}</Badge>
            <h1 className="text-2xl font-semibold">{docQuery.data.title}</h1>
          </div>
        )}
        <EditorChromeCollab
          key={reloadKey}
          docId={documentId}
          currentUser={{ id: user?.id ?? 0, name: user?.username ?? 'Pengguna' }}
          onCollabStatus={setCollabStatus}
          onEditorReady={setEditor}
          onAddComment={handleAddComment}
        />
      </Card>

      <ConfirmDialog
        open={pendingDelete}
        onOpenChange={setPendingDelete}
        title="Arsipkan dokumen?"
        description="Dokumen tidak akan muncul di daftar tapi tetap tersimpan untuk audit."
        confirmLabel="Arsipkan"
        destructive
        onConfirm={() => del.mutate()}
      />
    </PageContainer>
  );
}
