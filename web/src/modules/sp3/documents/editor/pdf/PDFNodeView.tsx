import { useCallback, useEffect, useRef, useState } from 'react';
import { NodeViewWrapper, type NodeViewProps } from '@tiptap/react';
import { Download, Maximize2, RefreshCw, FileText } from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@/ui/button';
import { Input } from '@/ui/input';
import {
  pdfDownloadURL,
  pdfViewURL,
  uploadPDF,
} from '@/api/sp3-pdf';
import { ApiError } from '@/api/types';
import { PDF_MAX_HEIGHT, PDF_MIN_HEIGHT } from './PDFNode';

// Inline PDF embed. Renders an <iframe> pointing at the serve endpoint so the
// browser-native viewer handles paging + zoom + search. Includes:
//  - Download button (uses ?download=1&name=<original> for save-as)
//  - Fullscreen button (open in new tab)
//  - Replace button (re-upload over the same node — new src/originalName)
//  - Caption input (editable when canEdit; read-only otherwise)
//  - Vertical resize handle at the bottom edge

export function PDFNodeView({ node, updateAttributes, editor }: NodeViewProps) {
  const attrs = node.attrs as {
    src: string;
    originalName: string;
    caption: string;
    height: number;
  };
  const canEdit = editor.isEditable;
  const [busy, setBusy] = useState(false);
  const [captionDraft, setCaptionDraft] = useState(attrs.caption);

  // Keep local caption draft in sync with external attribute changes (e.g.
  // when another user edits it via collab). Skip while the user is actively
  // editing (input focused).
  const captionRef = useRef<HTMLInputElement | null>(null);
  useEffect(() => {
    if (document.activeElement !== captionRef.current) {
      setCaptionDraft(attrs.caption);
    }
  }, [attrs.caption]);

  const commitCaption = useCallback(() => {
    if (captionDraft !== attrs.caption) {
      updateAttributes({ caption: captionDraft });
    }
  }, [captionDraft, attrs.caption, updateAttributes]);

  const onReplace = useCallback(async () => {
    if (busy) return;
    const input = document.createElement('input');
    input.type = 'file';
    input.accept = 'application/pdf';
    input.style.display = 'none';
    document.body.appendChild(input);
    input.click();
    const file: File | null = await new Promise((resolve) => {
      input.onchange = () => {
        resolve(input.files?.[0] ?? null);
        input.remove();
      };
    });
    if (!file) return;
    setBusy(true);
    const t = toast.loading(`Mengganti dengan ${file.name}…`);
    try {
      const up = await uploadPDF(file);
      updateAttributes({ src: up.filename, originalName: up.original_name });
      toast.success('PDF diganti', { id: t });
    } catch (err) {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal mengunggah';
      toast.error(msg, { id: t });
    } finally {
      setBusy(false);
    }
  }, [busy, updateAttributes]);

  // Vertical resize via pointer drag. Persists on pointerup.
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const dragRef = useRef<{ startY: number; startHeight: number } | null>(null);
  const onResizeDown = useCallback(
    (e: React.PointerEvent<HTMLDivElement>) => {
      if (!canEdit) return;
      e.preventDefault();
      dragRef.current = { startY: e.clientY, startHeight: attrs.height };
      (e.target as HTMLElement).setPointerCapture(e.pointerId);
    },
    [canEdit, attrs.height],
  );
  const onResizeMove = useCallback(
    (e: React.PointerEvent<HTMLDivElement>) => {
      if (!dragRef.current) return;
      const next = dragRef.current.startHeight + (e.clientY - dragRef.current.startY);
      const clamped = Math.min(PDF_MAX_HEIGHT, Math.max(PDF_MIN_HEIGHT, next));
      // Optimistic local update: write straight into the node attrs so the
      // iframe height tracks the pointer in real time.
      if (clamped !== attrs.height) updateAttributes({ height: clamped });
    },
    [attrs.height, updateAttributes],
  );
  const onResizeUp = useCallback(
    (e: React.PointerEvent<HTMLDivElement>) => {
      if (!dragRef.current) return;
      dragRef.current = null;
      try { (e.target as HTMLElement).releasePointerCapture(e.pointerId); } catch { /* ignore */ }
    },
    [],
  );

  if (!attrs.src) {
    // Defensive fallback — insertPDF should always set src, but if the doc
    // arrives without one (e.g. corrupted import), keep the node visible.
    return (
      <NodeViewWrapper className="sp3-pdf-embed">
        <div className="my-4 rounded-md border border-dashed border-border bg-muted/30 p-6 text-center text-sm text-muted-foreground">
          PDF belum ter-upload.
        </div>
      </NodeViewWrapper>
    );
  }

  const viewURL = pdfViewURL(attrs.src);
  const downloadURL = pdfDownloadURL(attrs.src, attrs.originalName);

  return (
    <NodeViewWrapper className="sp3-pdf-embed my-4">
      <div
        ref={wrapRef}
        className="relative rounded-md border border-border bg-background overflow-hidden"
        style={{ height: `${attrs.height}px` }}
      >
        {/* Action bar */}
        <div className="absolute top-2 right-2 z-10 flex items-center gap-1 rounded-md border border-border bg-card/90 backdrop-blur px-1 py-0.5 shadow-sm-soft">
          <a
            href={viewURL}
            target="_blank"
            rel="noopener noreferrer"
            title="Buka di tab baru"
            aria-label="Buka di tab baru"
            className="inline-flex items-center justify-center h-7 w-7 rounded text-muted-foreground hover:text-foreground hover:bg-accent"
          >
            <Maximize2 className="h-3.5 w-3.5" />
          </a>
          <a
            href={downloadURL}
            title="Download PDF"
            aria-label="Download PDF"
            className="inline-flex items-center justify-center h-7 w-7 rounded text-muted-foreground hover:text-foreground hover:bg-accent"
          >
            <Download className="h-3.5 w-3.5" />
          </a>
          {canEdit && (
            <Button
              variant="ghost"
              size="icon"
              className="h-7 w-7"
              title="Ganti PDF"
              aria-label="Ganti PDF"
              disabled={busy}
              onClick={onReplace}
            >
              <RefreshCw className="h-3.5 w-3.5" />
            </Button>
          )}
        </div>

        <iframe
          key={attrs.src}
          src={viewURL}
          title={attrs.originalName || attrs.caption || 'PDF'}
          className="h-full w-full"
          // sandbox is intentionally permissive enough for the browser PDF
          // viewer; tighter sandbox flags prevent the viewer from loading
          // helper scripts in some browsers.
        />

        {canEdit && (
          <div
            role="separator"
            aria-orientation="horizontal"
            title="Drag untuk mengubah tinggi"
            onPointerDown={onResizeDown}
            onPointerMove={onResizeMove}
            onPointerUp={onResizeUp}
            onPointerCancel={onResizeUp}
            className="absolute bottom-0 left-0 right-0 h-1.5 cursor-row-resize bg-transparent hover:bg-primary/40 active:bg-primary/60 transition-colors"
          />
        )}
      </div>

      {/* Caption */}
      <div className="mt-1.5 flex items-center gap-2 text-xs text-muted-foreground">
        <FileText className="h-3.5 w-3.5 shrink-0" />
        {canEdit ? (
          <Input
            ref={captionRef}
            value={captionDraft}
            onChange={(e) => setCaptionDraft(e.target.value)}
            onBlur={commitCaption}
            onKeyDown={(e) => {
              if (e.key === 'Enter') { e.preventDefault(); (e.target as HTMLInputElement).blur(); }
            }}
            placeholder={attrs.originalName ? `Caption (default: ${attrs.originalName})` : 'Caption (opsional)'}
            className="h-6 border-0 px-0 py-0 text-xs italic placeholder:text-muted-foreground/60 focus-visible:ring-0 focus-visible:ring-offset-0 bg-transparent"
          />
        ) : (
          <span className="italic">
            {attrs.caption || attrs.originalName || 'PDF'}
          </span>
        )}
      </div>
    </NodeViewWrapper>
  );
}
