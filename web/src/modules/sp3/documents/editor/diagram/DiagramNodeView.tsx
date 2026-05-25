import { NodeViewWrapper, type NodeViewProps } from '@tiptap/react';
import { useEffect, useState } from 'react';
import { Edit2, Trash2, Copy, Workflow } from 'lucide-react';
import { loadDriver } from './registry';
import type { DiagramDriver, DiagramKind } from './types';

type Mode = 'view' | 'edit';

export function DiagramNodeView(props: NodeViewProps) {
  const { node, editor, deleteNode } = props;
  const kind = (node.attrs.kind ?? 'mermaid') as DiagramKind;
  const source = String(node.attrs.source ?? '');
  const version = Number(node.attrs.version ?? 1);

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

  if (loadError) {
    return (
      <NodeViewWrapper className="my-4 border border-destructive/40 rounded-md p-3 text-sm">
        <div className="flex items-center gap-2 text-destructive">
          <Workflow className="w-4 h-4" />
          <span>Driver diagram gagal dimuat: {loadError}</span>
        </div>
      </NodeViewWrapper>
    );
  }

  if (!driver) {
    return (
      <NodeViewWrapper className="my-4 border border-border rounded-md p-6 text-sm text-muted-foreground">
        Memuat diagram…
      </NodeViewWrapper>
    );
  }

  const View = driver.View;

  async function copySource() {
    try { await navigator.clipboard.writeText(source); } catch { /* noop */ }
  }

  return (
    <NodeViewWrapper
      className="my-4 border border-border rounded-md group relative"
      data-diagram-id={node.attrs.diagramId}
      data-kind={kind}
    >
      {editable && (
        <div
          className={
            `absolute top-2 right-2 gap-1 bg-popover border border-border rounded shadow-sm p-1 z-10 ${
              props.selected ? 'flex' : 'hidden group-hover:flex'
            }`
          }
        >
          <button
            type="button"
            onClick={() => setMode('edit')}
            className="p-1 hover:bg-muted rounded"
            title="Edit"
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
          <View source={source} version={version} />
        </div>
      )}

      {mode === 'edit' && (
        <div className="p-4 text-sm text-muted-foreground">
          Editor diagram belum diimplementasi (Task 7).
          <button
            type="button"
            className="ml-2 underline"
            onClick={() => setMode('view')}
          >
            Tutup
          </button>
        </div>
      )}
    </NodeViewWrapper>
  );
}
