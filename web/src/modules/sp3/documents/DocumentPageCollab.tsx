import { useEffect, useState, useCallback } from 'react';
import type { Editor } from '@tiptap/core';
import { useParams, useNavigate, useLocation, Link } from 'react-router-dom';
import { ChevronLeft, History, MessageSquare, MoreHorizontal, Trash2 } from 'lucide-react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { fetchDocument, deleteDocument } from '@/api/sp3-document';
import { createComment } from '@/api/sp3-comment';
import type { JsonDoc } from './comments/types';
import { CommentMarginRail } from './comments/CommentMarginRail';
import { CommentSidebar } from './comments/CommentSidebar';
import { InlineCommentComposer } from './comments/InlineCommentComposer';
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
import { AckButton, AckChip } from './ack/AckWidgets';
import { PresencePeers } from './editor/PresencePeers';
import { CollabStatusPill } from './editor/CollabStatusPill';
import { SnapshotMenu } from './editor/SnapshotMenu';
import { ExportPdfButton } from './ExportPdfButton';
import { useResolvedRoles, canRead, canWrite, canDelete } from './hooks/useResolvedRoles';
import type { CollabStatus } from './editor/useCollabDoc';
import { WorkflowStatusBadge } from './workflow/WorkflowStatusBadge';
import { WorkflowActions, WorkflowSecondaryMenuItems } from './workflow/WorkflowActions';
import { WorkflowLockBanner } from './workflow/WorkflowLockBanner';
import type { DocumentStatus } from './workflow/types';
import { DocAuditPanel } from '../audit/DocAuditPanel';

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

  const location = useLocation();
  const pendingTemplateBody = (location.state as { applyTemplateBody?: unknown } | null)?.applyTemplateBody ?? null;
  const [templateApplied, setTemplateApplied] = useState(false);

  const maybeApplyTemplate = useCallback((ed: Editor) => {
    if (!pendingTemplateBody || templateApplied) return;
    if (!ed.isEmpty) {
      // Doc already has content (e.g., user navigated back). Don't overwrite.
      setTemplateApplied(true);
      nav(location.pathname, { replace: true, state: null });
      return;
    }
    ed.commands.setContent(pendingTemplateBody as never, false);
    setTemplateApplied(true);
    // Clear router state so refresh / back-nav doesn't re-apply the template.
    nav(location.pathname, { replace: true, state: null });
  }, [pendingTemplateBody, templateApplied, nav, location.pathname]);

  const [collabStatus, setCollabStatus] = useState<CollabStatus>({ status: 'loading' });
  const [pendingDelete, setPendingDelete] = useState(false);
  const [reloadKey, setReloadKey] = useState(0);
  const [editor, setEditor] = useState<Editor | null>(null);
  const [commentsOpen, setCommentsOpen] = useState(false);
  const [auditOpen, setAuditOpen] = useState(false);
  const [composing, setComposing] = useState<{
    anchorId: string;
    anchorQuote: string;
    position: { top: number; left: number };
  } | null>(null);

  const awareness = collabStatus.status === 'ready' ? collabStatus.provider.awareness : null;
  const { notify } = useCommentsSync(awareness, documentId);

  const postComment = useMutation({
    mutationFn: (input: { anchor_id: string; anchor_quote: string; body_json: JsonDoc }) =>
      createComment(documentId, input),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sp3-comments', documentId] });
      notify();
    },
  });

  // Triggered from the bubble toolbar's Comment button. Captures the selection,
  // applies a comment mark with a fresh UUID, then opens the inline composer
  // anchored just below the selection. The composer's onSubmit posts the
  // comment; onCancel rolls back the just-applied mark for that anchor id.
  const handleAddComment = useCallback(() => {
    if (!editor) return;
    const { from, to } = editor.state.selection;
    if (from === to) return;
    const anchorId = crypto.randomUUID();
    const anchorQuote = editor.state.doc.textBetween(from, to, ' ').slice(0, 200);
    (editor as unknown as { chain: () => { focus: () => { setMark: (n: string, a: object) => { run: () => boolean } } } })
      .chain().focus().setMark('comment', { id: anchorId, resolved: false }).run();
    const end = editor.view.coordsAtPos(to);
    setComposing({
      anchorId,
      anchorQuote,
      position: { top: end.bottom + 8, left: end.left },
    });
  }, [editor]);

  const handleComposerSubmit = useCallback((body_json: JsonDoc) => {
    if (!composing) return;
    postComment.mutate({
      anchor_id: composing.anchorId,
      anchor_quote: composing.anchorQuote,
      body_json,
    });
    setComposing(null);
  }, [composing, postComment]);

  const handleComposerCancel = useCallback(() => {
    if (!editor || !composing) { setComposing(null); return; }
    // Find the range carrying our specific anchor and remove the mark there.
    let from = -1;
    let to = -1;
    editor.state.doc.descendants((node, pos) => {
      node.marks.forEach((m) => {
        if (m.type.name === 'comment' && m.attrs.id === composing.anchorId) {
          if (from === -1) from = pos;
          to = pos + node.nodeSize;
        }
      });
      return true;
    });
    if (from !== -1 && to !== -1) {
      const tr = editor.state.tr.removeMark(from, to, editor.schema.marks.comment);
      editor.view.dispatch(tr);
    }
    setComposing(null);
  }, [editor, composing]);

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
        <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b flex items-center justify-between gap-2 mb-4">
          <Link to={`/sp3/workspaces/${workspaceId}`} className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
            <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
          </Link>
        </header>
        <Card className="p-6">
          {docQuery.data && (
            <>
              <div className="mb-4 flex flex-wrap items-center gap-2">
                <Badge variant="outline">{TYPE_LABEL[docQuery.data.type] ?? docQuery.data.type}</Badge>
                {docQuery.data.document_number && (
                  <span className="font-mono text-sm text-muted-foreground select-all">
                    {docQuery.data.document_number}
                  </span>
                )}
                <h1 className="text-2xl font-semibold">{docQuery.data.title}</h1>
                <WorkflowStatusBadge status={docQuery.data.status as DocumentStatus} />
                <AckChip docId={documentId} showOwnerView={false} />
              </div>
              <PublishedView docId={documentId} />
              <AckButton docId={documentId} showOwnerView={false} />
            </>
          )}
        </Card>
      </PageContainer>
    );
  }

  // Editor / live-viewer path -------------------------------------------------
  // Workflow status lock — approved & archived are read-only at the editor
  // level. The collab-authz tier ('viewer') already enforces this server-side;
  // this flag mirrors that on the client so the TipTap editor never allows
  // local edits to appear before being rejected by the server.
  const docStatus = docQuery.data?.status as DocumentStatus | undefined;
  const isStatusLocked = docStatus === 'approved' || docStatus === 'archived';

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
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b flex items-center justify-between gap-2 mb-4">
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
          <Button
            variant={commentsOpen ? 'secondary' : 'ghost'}
            size="icon"
            onClick={() => setCommentsOpen((v) => !v)}
            title={commentsOpen ? 'Tutup panel komentar' : 'Buka panel komentar'}
            aria-label="Toggle panel komentar"
          >
            <MessageSquare className="h-4 w-4" />
          </Button>
          <Button
            variant={auditOpen ? 'secondary' : 'ghost'}
            size="icon"
            onClick={() => setAuditOpen((v) => !v)}
            title={auditOpen ? 'Tutup riwayat' : 'Buka riwayat'}
            aria-label="Toggle riwayat dokumen"
          >
            <History className="h-4 w-4" />
          </Button>
          <ExportPdfButton docId={documentId} />
          <SnapshotMenu docId={documentId} canWrite={writable} />
          {(writable || canDelete(roles, docQuery.data?.created_by, user?.id)) && docQuery.data && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="sm" aria-label="Aksi lain"><MoreHorizontal className="h-4 w-4" /></Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <WorkflowSecondaryMenuItems
                  docID={docQuery.data.id}
                  currentStatus={docQuery.data.status as DocumentStatus}
                />
                {canDelete(roles, docQuery.data?.created_by, user?.id) && (
                  <DropdownMenuItem onSelect={() => setPendingDelete(true)} className="text-destructive">
                    <Trash2 className="h-4 w-4 mr-2" /> Arsipkan
                  </DropdownMenuItem>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
      </header>

      <div className="flex gap-4 items-stretch">
        <Card className="flex-1 min-w-0 p-6">
          {docQuery.data && (
            <div className="mb-6 space-y-3">
              <div className="flex items-center gap-3 text-sm">
                <Badge variant="outline" className="uppercase tracking-wide font-medium">
                  {TYPE_LABEL[docQuery.data.type] ?? docQuery.data.type}
                </Badge>
                {docQuery.data.document_number ? (
                  <span className="font-mono text-muted-foreground select-all">
                    {docQuery.data.document_number}
                  </span>
                ) : (
                  <span className="text-xs italic text-muted-foreground/70">
                    belum bernomor
                  </span>
                )}
              </div>
              <h1 className="text-3xl font-semibold tracking-tight leading-tight">
                {docQuery.data.title}
              </h1>
              <div className="flex items-center gap-2 flex-wrap">
                <WorkflowStatusBadge status={docQuery.data.status as DocumentStatus} />
                <WorkflowActions docID={docQuery.data.id} currentStatus={docQuery.data.status as DocumentStatus} />
                <AckChip docId={documentId} showOwnerView={true} />
              </div>
            </div>
          )}
          {docQuery.data && (
            <WorkflowLockBanner status={docQuery.data.status as DocumentStatus} />
          )}
          <EditorChromeCollab
            key={reloadKey}
            docId={documentId}
            currentUser={{ id: user?.id ?? 0, name: user?.username ?? 'Pengguna' }}
            workspaceId={workspaceId}
            onCollabStatus={setCollabStatus}
            onEditorReady={(ed) => { setEditor(ed); maybeApplyTemplate(ed); }}
            onAddComment={handleAddComment}
            lockedByStatus={isStatusLocked}
          />
        </Card>
        {!commentsOpen && !auditOpen && (
          <CommentMarginRail
            docId={documentId}
            workspaceId={workspaceId}
            currentUserId={user?.id ?? 0}
            canWrite={writable}
            editor={editor}
            hidden={false}
          />
        )}

        {commentsOpen && (
          <CommentSidebar
            docId={documentId}
            workspaceId={workspaceId}
            currentUserId={user?.id ?? 0}
            canWrite={writable}
            isAnchorAlive={isAnchorAlive}
            onClose={() => setCommentsOpen(false)}
            onSelectAnchor={handleSelectAnchor}
          />
        )}

        {auditOpen && (
          <DocAuditPanel docId={documentId} onClose={() => setAuditOpen(false)} />
        )}
      </div>

      <ConfirmDialog
        open={pendingDelete}
        onOpenChange={setPendingDelete}
        title="Arsipkan dokumen?"
        description="Dokumen tidak akan muncul di daftar tapi tetap tersimpan untuk audit."
        confirmLabel="Arsipkan"
        destructive
        onConfirm={() => del.mutate()}
      />

      {composing && (
        <InlineCommentComposer
          position={composing.position}
          authorName={user?.username ?? 'Pengguna'}
          authorColor={userColor(user?.id ?? 0)}
          workspaceId={workspaceId}
          onSubmit={handleComposerSubmit}
          onCancel={handleComposerCancel}
        />
      )}
    </PageContainer>
  );
}

const PALETTE = ['#7c3aed', '#0ea5e9', '#22c55e', '#f59e0b', '#ef4444', '#ec4899', '#14b8a6', '#8b5cf6', '#f97316', '#06b6d4'];
function userColor(id: number): string {
  return PALETTE[Math.abs(id) % PALETTE.length];
}
