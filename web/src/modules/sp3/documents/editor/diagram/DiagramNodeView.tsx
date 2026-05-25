import { NodeViewWrapper, type NodeViewProps } from '@tiptap/react';
import { useCallback, useEffect, useRef, useState } from 'react';
import type { CSSProperties } from 'react';
import { Edit2, Trash2, Copy, Workflow, AlignLeft, AlignCenter, AlignRight } from 'lucide-react';
import { loadDriver } from './registry';
import type { DiagramDriver, DiagramKind } from './types';
import { useDiagramLock } from './useDiagramLock';
import { DiagramLockBanner } from './DiagramLockBanner';

type Mode = 'view' | 'edit';

const MIN_WIDTH = 200;

type Align = 'left' | 'center' | 'right';
const ALIGN_JUSTIFY: Record<Align, CSSProperties['justifyContent']> = {
  left: 'flex-start',
  center: 'center',
  right: 'flex-end',
};

export function DiagramNodeView(props: NodeViewProps) {
  const { node, editor, deleteNode } = props;
  const kind = (node.attrs.kind ?? 'mermaid') as DiagramKind;
  const source = String(node.attrs.source ?? '');
  const version = Number(node.attrs.version ?? 1);
  const align = ((node.attrs.align as string) || 'left') as Align;

  // TODO(task-7): mode state resets on NodeView remount (TipTap remounts on
  // structural changes/collab restore). Editor (Task 7) flushes source via
  // debounced updateAttributes, so worst-case loss is ~300ms of typing — but
  // if remount frequency becomes a problem, persist edit state in
  // editor.storage.diagram.
  const [mode, setMode] = useState<Mode>('view');
  const [driver, setDriver] = useState<DiagramDriver | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    loadDriver(kind)
      .then((d) => { if (!cancelled) setDriver(d); })
      .catch((e: unknown) => {
        if (!cancelled) setLoadError(e instanceof Error ? e.message : String(e));
      });
    return () => { cancelled = true; };
  }, [kind]);

  const editable = editor.isEditable;

  const provider = editor.storage.collabBridge?.provider ?? null;
  const lock = useDiagramLock(provider, node.attrs.diagramId as string | null);

  const containerRef = useRef<HTMLDivElement | null>(null);
  const initialWidth = (node.attrs.width as number | null) ?? null;
  const [width, setWidth] = useState<number | null>(initialWidth);
  const draggingRef = useRef<{ startX: number; startWidth: number } | null>(null);

  useEffect(() => {
    setWidth((node.attrs.width as number | null) ?? null);
  }, [node.attrs.width]);

  const onResizeDown = useCallback((e: React.PointerEvent<HTMLDivElement>) => {
    if (!editable) return;
    e.preventDefault();
    e.stopPropagation();
    const measured = width ?? containerRef.current?.getBoundingClientRect().width ?? 0;
    draggingRef.current = { startX: e.clientX, startWidth: measured };
    (e.target as HTMLElement).setPointerCapture(e.pointerId);
  }, [editable, width]);

  const onResizeMove = useCallback((e: React.PointerEvent<HTMLDivElement>) => {
    const drag = draggingRef.current;
    if (!drag) return;
    const next = Math.max(MIN_WIDTH, Math.round(drag.startWidth + (e.clientX - drag.startX)));
    setWidth(next);
  }, []);

  const onResizeUp = useCallback((e: React.PointerEvent<HTMLDivElement>) => {
    const drag = draggingRef.current;
    if (!drag) return;
    draggingRef.current = null;
    try { (e.target as HTMLElement).releasePointerCapture(e.pointerId); } catch { /* ignore */ }
    if (width !== null && width !== drag.startWidth) {
      props.updateAttributes({ width });
    }
  }, [props, width]);

  function enterEdit() {
    if (lock.lockedByOther) return;
    lock.acquire();
    setMode('edit');
  }

  function exitEdit() {
    lock.release();
    setMode('view');
  }

  if (loadError) {
    return (
      <NodeViewWrapper as="div" className="my-4 flex" style={{ justifyContent: ALIGN_JUSTIFY[align] }}>
        <div className="border border-destructive/40 rounded-md p-3 text-sm">
          <div className="flex items-center gap-2 text-destructive">
            <Workflow className="w-4 h-4" />
            <span>Driver diagram gagal dimuat: {loadError}</span>
          </div>
        </div>
      </NodeViewWrapper>
    );
  }

  if (!driver) {
    return (
      <NodeViewWrapper as="div" className="my-4 flex" style={{ justifyContent: ALIGN_JUSTIFY[align] }}>
        <div className="border border-border rounded-md p-6 text-sm text-muted-foreground">
          Memuat diagram…
        </div>
      </NodeViewWrapper>
    );
  }

  const View = driver.View;

  async function copySource() {
    try { await navigator.clipboard.writeText(source); } catch { /* noop */ }
  }

  return (
    <NodeViewWrapper
      as="div"
      className="my-4 flex"
      style={{ justifyContent: ALIGN_JUSTIFY[align] }}
      data-diagram-id={node.attrs.diagramId}
      data-kind={kind}
    >
      <div
        ref={containerRef}
        className="border border-border rounded-md group relative inline-block max-w-full"
        style={width ? { width: `${width}px` } : undefined}
      >
        {lock.lockedByOther && (
          <DiagramLockBanner
            userName={lock.lockedByOther.userName}
            userColor={lock.lockedByOther.userColor}
          />
        )}
        {editable && mode === 'view' && (
          <div
            className={
              `absolute top-2 right-2 gap-1 bg-popover border border-border rounded shadow-sm p-1 z-10 ${
                props.selected ? 'flex' : 'hidden group-hover:flex'
              }`
            }
          >
            <button
              type="button"
              onClick={() => props.updateAttributes({ align: 'left' })}
              className={`p-1 rounded ${align === 'left' ? 'bg-accent text-accent-foreground' : 'hover:bg-muted'}`}
              title="Rata kiri"
              aria-label="Rata kiri"
            >
              <AlignLeft className="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              onClick={() => props.updateAttributes({ align: 'center' })}
              className={`p-1 rounded ${align === 'center' ? 'bg-accent text-accent-foreground' : 'hover:bg-muted'}`}
              title="Rata tengah"
              aria-label="Rata tengah"
            >
              <AlignCenter className="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              onClick={() => props.updateAttributes({ align: 'right' })}
              className={`p-1 rounded ${align === 'right' ? 'bg-accent text-accent-foreground' : 'hover:bg-muted'}`}
              title="Rata kanan"
              aria-label="Rata kanan"
            >
              <AlignRight className="w-3.5 h-3.5" />
            </button>
            <div className="w-px h-5 bg-border mx-0.5" />
            <button
              type="button"
              onClick={enterEdit}
              disabled={!!lock.lockedByOther}
              className={`p-1 rounded ${lock.lockedByOther ? 'opacity-40 cursor-not-allowed' : 'hover:bg-muted'}`}
              title={lock.lockedByOther ? `Sedang diedit oleh ${lock.lockedByOther.userName}` : 'Edit'}
              aria-label="Edit diagram"
            >
              <Edit2 className="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              onClick={copySource}
              className="p-1 hover:bg-muted rounded"
              title="Salin kode"
              aria-label="Salin kode diagram"
            >
              <Copy className="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              onClick={() => deleteNode()}
              className="p-1 hover:bg-muted rounded text-destructive"
              title="Hapus"
              aria-label="Hapus diagram"
            >
              <Trash2 className="w-3.5 h-3.5" />
            </button>
          </div>
        )}

        {mode === 'view' && (
          <div className="p-4">
            <View source={source} version={version} preview={String(node.attrs.preview ?? '')} />
          </div>
        )}

        {mode === 'edit' && (
          <driver.Editor
            source={source}
            version={version}
            onChange={(next, extras) => {
              const update: { source: string; preview?: string } = { source: next };
              if (extras?.preview !== undefined) update.preview = extras.preview;
              props.updateAttributes(update);
              lock.acquire(); // re-arm 30s idle timer on every persisted change
            }}
            onClose={exitEdit}
          />
        )}

        {editable && mode === 'view' && (props.selected || width !== null) && (
          <div
            role="slider"
            aria-label="Resize diagram"
            aria-valuenow={width ?? 0}
            aria-valuemin={MIN_WIDTH}
            onPointerDown={onResizeDown}
            onPointerMove={onResizeMove}
            onPointerUp={onResizeUp}
            onPointerCancel={onResizeUp}
            className="absolute -right-1 -bottom-1 w-3 h-3 rounded-sm bg-primary border-2 border-background cursor-se-resize shadow-sm z-10"
          />
        )}
      </div>
    </NodeViewWrapper>
  );
}
