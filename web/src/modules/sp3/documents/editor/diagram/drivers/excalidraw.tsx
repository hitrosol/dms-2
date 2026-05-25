import { useCallback, useEffect, useRef, useState } from 'react';
import { AlertTriangle, Save, LogOut, X, Check } from 'lucide-react';
import '@excalidraw/excalidraw/index.css';
import type { DiagramDriver, DriverEditorProps, DriverViewProps } from '../types';

let excalidrawPromise: Promise<typeof import('@excalidraw/excalidraw')> | null = null;
function getExcalidraw() {
  if (!excalidrawPromise) {
    excalidrawPromise = import('@excalidraw/excalidraw');
  }
  return excalidrawPromise;
}

interface SceneData {
  elements: readonly unknown[];
  appState: {
    viewBackgroundColor: string;
    gridSize: number | null;
  };
}

interface ExcalidrawApi {
  getSceneElements(): readonly unknown[];
  getAppState(): Record<string, unknown>;
}

function parseSource(source: string): SceneData | { error: string } {
  const trimmed = source.trim();
  if (trimmed.length === 0) {
    return { elements: [], appState: { viewBackgroundColor: '#ffffff', gridSize: null } };
  }
  try {
    const obj = JSON.parse(trimmed);
    if (typeof obj !== 'object' || obj === null) return { error: 'Source bukan objek JSON' };
    const elements = Array.isArray(obj.elements) ? obj.elements : [];
    const appState = (obj.appState && typeof obj.appState === 'object') ? obj.appState : {};
    return {
      elements,
      appState: {
        viewBackgroundColor: typeof appState.viewBackgroundColor === 'string' ? appState.viewBackgroundColor : '#ffffff',
        gridSize: typeof appState.gridSize === 'number' ? appState.gridSize : null,
      },
    };
  } catch (e: unknown) {
    return { error: e instanceof Error ? e.message : String(e) };
  }
}

function serializeScene(elements: readonly unknown[], appState: Record<string, unknown>): string {
  return JSON.stringify({
    elements,
    appState: {
      viewBackgroundColor: typeof appState.viewBackgroundColor === 'string' ? appState.viewBackgroundColor : '#ffffff',
      gridSize: typeof appState.gridSize === 'number' ? appState.gridSize : null,
    },
  });
}

function ExcalidrawView({ source, version }: DriverViewProps) {
  void version;
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const parsed = parseSource(source);
    if ('error' in parsed) {
      setError(parsed.error);
      return;
    }
    if (parsed.elements.length === 0) {
      setError(null);
      return;
    }
    (async () => {
      try {
        const mod = await getExcalidraw();
        if (cancelled) return;
        const svg = await mod.exportToSvg({
          elements: parsed.elements as Parameters<typeof mod.exportToSvg>[0]['elements'],
          appState: {
            ...parsed.appState,
            exportBackground: true,
            exportWithDarkMode: false,
          } as Parameters<typeof mod.exportToSvg>[0]['appState'],
          files: {},
        });
        if (cancelled || !containerRef.current) return;
        svg.setAttribute('style', 'max-width: 100%; height: auto;');
        containerRef.current.innerHTML = '';
        containerRef.current.appendChild(svg);
        setError(null);
      } catch (e: unknown) {
        if (cancelled) return;
        setError(e instanceof Error ? e.message : String(e));
      }
    })();
    return () => { cancelled = true; };
  }, [source]);

  const parsed = parseSource(source);
  if ('error' in parsed) {
    return (
      <div className="text-sm text-destructive flex items-start gap-2">
        <AlertTriangle className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          Data diagram tidak valid.
          <details className="mt-1 text-xs">
            <summary className="cursor-pointer">Detail kesalahan</summary>
            <span className="font-mono">{parsed.error}</span>
          </details>
        </div>
      </div>
    );
  }

  if (parsed.elements.length === 0) {
    return (
      <div className="text-sm text-muted-foreground italic">
        Diagram kosong. Klik Edit untuk menggambar.
      </div>
    );
  }

  if (error) {
    return (
      <div className="text-sm text-destructive flex items-start gap-2">
        <AlertTriangle className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          Diagram gagal di-render.
          <details className="mt-1 text-xs">
            <summary className="cursor-pointer">Detail kesalahan</summary>
            <span className="font-mono">{error}</span>
          </details>
        </div>
      </div>
    );
  }

  return <div ref={containerRef} className="sp3-excalidraw-svg flex justify-center" />;
}

function ExcalidrawEditor({ source, version, onChange, onClose }: DriverEditorProps) {
  void version;
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const [ExcalidrawComponent, setExcalidrawComponent] = useState<React.ComponentType<Record<string, unknown>> | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const onChangeRef = useRef(onChange);
  const apiRef = useRef<ExcalidrawApi | null>(null);
  const hasBaselinedRef = useRef(false);
  const [savedSource, setSavedSource] = useState<string>(source);
  const [savedIndicator, setSavedIndicator] = useState(false);
  useEffect(() => { onChangeRef.current = onChange; }, [onChange]);

  // Lazy load Excalidraw.
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const mod = await getExcalidraw();
        if (cancelled) return;
        setExcalidrawComponent(() => mod.Excalidraw as unknown as React.ComponentType<Record<string, unknown>>);
      } catch (e: unknown) {
        if (cancelled) return;
        setLoadError(e instanceof Error ? e.message : String(e));
      }
    })();
    return () => { cancelled = true; };
  }, []);

  // Initial scene parsed from source ONCE (locked at mount).
  const initialData = useState(() => {
    const parsed = parseSource(source);
    if ('error' in parsed) {
      return { elements: [], appState: { viewBackgroundColor: '#ffffff', gridSize: null } };
    }
    return { elements: parsed.elements, appState: parsed.appState };
  })[0];

  // Auto-focus wrapper so Esc fires.
  useEffect(() => { wrapperRef.current?.focus(); }, []);

  const isDirty = useCallback((): boolean => {
    if (!apiRef.current || !hasBaselinedRef.current) return false;
    const current = serializeScene(apiRef.current.getSceneElements(), apiRef.current.getAppState());
    return current !== savedSource;
  }, [savedSource]);

  const handleExcalidrawChange = useCallback((elements: readonly unknown[], appState: Record<string, unknown>) => {
    if (!hasBaselinedRef.current) {
      hasBaselinedRef.current = true;
      setSavedSource(serializeScene(elements, appState));
    }
  }, []);

  const handleSave = useCallback(() => {
    if (!apiRef.current) return;
    const next = serializeScene(apiRef.current.getSceneElements(), apiRef.current.getAppState());
    onChangeRef.current(next);
    setSavedSource(next);
    hasBaselinedRef.current = true;
    setSavedIndicator(true);
    window.setTimeout(() => setSavedIndicator(false), 1500);
  }, []);

  const handleSaveExit = useCallback(() => {
    if (apiRef.current) {
      const next = serializeScene(apiRef.current.getSceneElements(), apiRef.current.getAppState());
      onChangeRef.current(next);
    }
    onClose();
  }, [onClose]);

  const handleClose = useCallback(() => {
    if (isDirty()) {
      const proceed = window.confirm('Ada perubahan yang belum disimpan. Tutup tanpa simpan?');
      if (!proceed) return;
    }
    onClose();
  }, [isDirty, onClose]);

  if (loadError) {
    return (
      <div className="fixed inset-0 z-[10000] flex items-center justify-center bg-background/95 p-8 text-destructive">
        <AlertTriangle className="w-5 h-5 mr-2" />
        <span>Driver Excalidraw gagal dimuat: {loadError}</span>
      </div>
    );
  }

  if (!ExcalidrawComponent) {
    return (
      <div className="fixed inset-0 z-[10000] flex items-center justify-center bg-background/95 text-muted-foreground">
        Memuat editor Excalidraw…
      </div>
    );
  }

  return (
    <div
      ref={wrapperRef}
      tabIndex={-1}
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.preventDefault();
          handleClose();
        }
      }}
      role="dialog"
      aria-modal="true"
      className="fixed inset-0 z-[10000] flex flex-col bg-background outline-none"
    >
      <div className="flex items-center justify-between border-b border-border px-3 py-2 bg-muted/40 shrink-0">
        <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
          Excalidraw diagram
        </span>
        <div className="flex items-center gap-2">
          {savedIndicator && (
            <span className="text-xs text-green-700 flex items-center gap-1">
              <Check className="w-3.5 h-3.5" />
              Tersimpan
            </span>
          )}
          <button
            type="button"
            onClick={handleSave}
            className="text-xs px-3 py-1.5 rounded border border-border bg-background hover:bg-muted flex items-center gap-1.5"
            title="Simpan tanpa keluar"
          >
            <Save className="w-3.5 h-3.5" />
            Save
          </button>
          <button
            type="button"
            onClick={handleSaveExit}
            className="text-xs px-3 py-1.5 rounded bg-primary text-primary-foreground hover:opacity-90 flex items-center gap-1.5"
            title="Simpan dan tutup"
          >
            <LogOut className="w-3.5 h-3.5" />
            Save &amp; Exit
          </button>
          <button
            type="button"
            onClick={handleClose}
            className="text-xs px-3 py-1.5 rounded border border-border bg-background hover:bg-muted text-destructive flex items-center gap-1.5"
            title="Tutup tanpa menyimpan"
          >
            <X className="w-3.5 h-3.5" />
            Close
          </button>
        </div>
      </div>
      <div className="flex-1 min-h-0">
        <ExcalidrawComponent
          initialData={initialData}
          excalidrawAPI={(api: ExcalidrawApi) => { apiRef.current = api; }}
          onChange={handleExcalidrawChange}
        />
      </div>
    </div>
  );
}

const driver: DiagramDriver = {
  kind: 'excalidraw',
  label: 'Excalidraw',
  iconName: 'Pencil',
  defaultSource: JSON.stringify({
    elements: [],
    appState: { viewBackgroundColor: '#ffffff', gridSize: null },
  }),
  validate: undefined,
  View: ExcalidrawView,
  Editor: ExcalidrawEditor,
  maxSourceBytes: 256 * 1024,
};

export default driver;
