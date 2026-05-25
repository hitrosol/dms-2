import { useEffect, useRef, useState, useCallback } from 'react';
import { AlertTriangle } from 'lucide-react';
import '@excalidraw/excalidraw/index.css';
import type { DiagramDriver, DriverEditorProps, DriverViewProps } from '../types';

// Lazy load Excalidraw module. Cached promise so multiple Excalidraw nodes share the chunk.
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
        // exportToSvg returns an SVGSVGElement. Force max-width + auto-height for resize fit.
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

interface ExcalidrawApi {
  getSceneElements(): readonly unknown[];
  getAppState(): Record<string, unknown>;
}

function ExcalidrawEditor({ source, version, onChange, onClose }: DriverEditorProps) {
  void version;
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const [ExcalidrawComponent, setExcalidrawComponent] = useState<React.ComponentType<Record<string, unknown>> | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const onChangeRef = useRef(onChange);
  const apiRef = useRef<ExcalidrawApi | null>(null);
  useEffect(() => { onChangeRef.current = onChange; }, [onChange]);

  // Lazy load Excalidraw component once.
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

  // Parse initial source once at mount.
  const initialData = useState(() => {
    const parsed = parseSource(source);
    if ('error' in parsed) {
      return { elements: [], appState: { viewBackgroundColor: '#ffffff', gridSize: null } };
    }
    return { elements: parsed.elements, appState: parsed.appState };
  })[0];

  // Build minimal serialized scene from elements + appState.
  function serializeScene(elements: readonly unknown[], appState: Record<string, unknown>): string {
    const minimal = {
      elements,
      appState: {
        viewBackgroundColor: typeof appState.viewBackgroundColor === 'string' ? appState.viewBackgroundColor : '#ffffff',
        gridSize: typeof appState.gridSize === 'number' ? appState.gridSize : null,
      },
    };
    return JSON.stringify(minimal);
  }

  // Debounced onChange: serialize scene to source attr (background flush during editing).
  const debounceTimerRef = useRef<number | null>(null);
  const handleChange = useCallback((elements: readonly unknown[], appState: Record<string, unknown>) => {
    if (debounceTimerRef.current !== null) window.clearTimeout(debounceTimerRef.current);
    debounceTimerRef.current = window.setTimeout(() => {
      onChangeRef.current(serializeScene(elements, appState));
    }, 500);
  }, []);

  // Flush pending change synchronously via API ref + close (parity with Mermaid Esc/Selesai).
  const flushAndClose = useCallback(() => {
    if (debounceTimerRef.current !== null) {
      window.clearTimeout(debounceTimerRef.current);
      debounceTimerRef.current = null;
    }
    const api = apiRef.current;
    if (api) {
      try {
        onChangeRef.current(serializeScene(api.getSceneElements(), api.getAppState()));
      } catch {
        // ignore — best-effort flush; debounced background flush already covered most state
      }
    }
    onClose();
  }, [onClose]);

  // Auto-focus wrapper + Esc to close.
  useEffect(() => {
    wrapperRef.current?.focus();
  }, []);

  if (loadError) {
    return (
      <div className="p-4 text-sm text-destructive flex items-start gap-2">
        <AlertTriangle className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          Driver Excalidraw gagal dimuat.
          <details className="mt-1 text-xs">
            <summary className="cursor-pointer">Detail kesalahan</summary>
            <span className="font-mono">{loadError}</span>
          </details>
        </div>
      </div>
    );
  }

  if (!ExcalidrawComponent) {
    return (
      <div className="p-6 text-sm text-muted-foreground">Memuat editor Excalidraw…</div>
    );
  }

  // First-edit heuristic: at MOUNT time, does source have any elements?
  // If empty → user is starting fresh → open maximized modal for room to draw.
  // Locked at mount via useState initializer so the modal stays open while
  // user draws (otherwise the first debounced flush would re-evaluate to
  // false and visually collapse the modal mid-edit).
  const [isFirstEdit] = useState<boolean>(() => {
    const parsed = parseSource(source);
    return !('error' in parsed) && parsed.elements.length === 0;
  });

  const editorBody = (
    <>
      <div className="flex items-center justify-between border-b border-border px-3 py-2 bg-muted/40">
        <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
          Excalidraw diagram{isFirstEdit ? ' — gambar dulu, klik Selesai saat selesai' : ''}
        </span>
        <button
          type="button"
          onClick={flushAndClose}
          className="text-xs px-2 py-1 rounded bg-primary text-primary-foreground hover:opacity-90"
        >
          Selesai
        </button>
      </div>
      <div className={isFirstEdit ? 'flex-1 min-h-0' : 'h-[500px]'}>
        <ExcalidrawComponent
          initialData={initialData}
          onChange={handleChange}
          excalidrawAPI={(api: ExcalidrawApi) => { apiRef.current = api; }}
        />
      </div>
    </>
  );

  if (isFirstEdit) {
    return (
      <div
        ref={wrapperRef}
        tabIndex={-1}
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            e.preventDefault();
            flushAndClose();
          }
        }}
        className="fixed inset-0 z-50 flex flex-col bg-background border border-border outline-none"
      >
        {editorBody}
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
          flushAndClose();
        }
      }}
      className="border border-border rounded-md overflow-hidden outline-none"
    >
      {editorBody}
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
