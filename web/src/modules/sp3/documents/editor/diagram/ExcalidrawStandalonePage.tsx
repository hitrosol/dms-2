import { useCallback, useEffect, useRef, useState } from 'react';
import { Save, LogOut, X, AlertTriangle, Check } from 'lucide-react';
import '@excalidraw/excalidraw/index.css';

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

let excalidrawPromise: Promise<typeof import('@excalidraw/excalidraw')> | null = null;
function getExcalidraw() {
  if (!excalidrawPromise) {
    excalidrawPromise = import('@excalidraw/excalidraw');
  }
  return excalidrawPromise;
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

export default function ExcalidrawStandalonePage() {
  const [ExcalidrawComponent, setExcalidrawComponent] = useState<React.ComponentType<Record<string, unknown>> | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [initialData, setInitialData] = useState<SceneData | null>(null);
  const [savedSource, setSavedSource] = useState<string | null>(null); // last source sent to parent (or initial)
  const [savedIndicator, setSavedIndicator] = useState(false);
  const apiRef = useRef<ExcalidrawApi | null>(null);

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

  // Handshake with opener: send ready, receive init.
  useEffect(() => {
    function onMessage(e: MessageEvent) {
      const data = e.data as { type?: string; source?: string };
      if (!data || typeof data !== 'object') return;
      if (data.type === 'excalidraw-init' && typeof data.source === 'string') {
        const parsed = parseSource(data.source);
        if (!('error' in parsed)) {
          setInitialData(parsed);
          setSavedSource(data.source);
        } else {
          setInitialData({ elements: [], appState: { viewBackgroundColor: '#ffffff', gridSize: null } });
          setSavedSource('');
        }
      }
    }
    window.addEventListener('message', onMessage);
    // Tell opener we are ready.
    if (window.opener) {
      window.opener.postMessage({ type: 'excalidraw-ready' }, '*');
    }
    return () => window.removeEventListener('message', onMessage);
  }, []);

  const isDirty = useCallback(() => {
    if (!apiRef.current || savedSource === null) return false;
    const current = serializeScene(apiRef.current.getSceneElements(), apiRef.current.getAppState());
    return current !== savedSource;
  }, [savedSource]);

  // Warn on unload if dirty.
  useEffect(() => {
    function onBeforeUnload(e: BeforeUnloadEvent) {
      if (isDirty()) {
        e.preventDefault();
        e.returnValue = '';
      }
    }
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [isDirty]);

  const sendSave = useCallback((): string | null => {
    if (!apiRef.current) return null;
    const source = serializeScene(apiRef.current.getSceneElements(), apiRef.current.getAppState());
    if (window.opener) {
      window.opener.postMessage({ type: 'excalidraw-save', source }, '*');
    }
    setSavedSource(source);
    return source;
  }, []);

  const handleSave = useCallback(() => {
    sendSave();
    setSavedIndicator(true);
    window.setTimeout(() => setSavedIndicator(false), 1500);
  }, [sendSave]);

  const handleSaveExit = useCallback(() => {
    sendSave();
    if (window.opener) window.opener.postMessage({ type: 'excalidraw-close' }, '*');
    window.close();
  }, [sendSave]);

  const handleClose = useCallback(() => {
    if (isDirty()) {
      const proceed = window.confirm('Ada perubahan yang belum disimpan. Tutup tanpa simpan?');
      if (!proceed) return;
    }
    if (window.opener) window.opener.postMessage({ type: 'excalidraw-close' }, '*');
    window.close();
  }, [isDirty]);

  if (loadError) {
    return (
      <div className="h-screen flex items-center justify-center p-8 text-destructive">
        <AlertTriangle className="w-5 h-5 mr-2" />
        <span>Gagal memuat Excalidraw: {loadError}</span>
      </div>
    );
  }

  if (!ExcalidrawComponent || initialData === null) {
    return (
      <div className="h-screen flex items-center justify-center text-muted-foreground">
        Memuat editor Excalidraw…
      </div>
    );
  }

  return (
    <div className="h-screen w-screen flex flex-col">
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
        />
      </div>
    </div>
  );
}
