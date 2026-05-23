import { useEffect, useRef, useState, useCallback } from 'react';
import { updateDocument, beaconUpdate } from '@/api/sp3-document';
import type { UpdateDocumentInput } from '../types';
import type { SaveStatus } from '../editor/SaveStatusPill';

interface Args {
  documentId: number;
  content: unknown;
  debounceMs?: number;
  enabled: boolean;
}

interface ReturnShape {
  saveStatus: SaveStatus;
  /** Force a manual save (cancel debounce, save_type='manual'). Awaited. */
  forceManualSave: () => Promise<void>;
  /** Best-effort flush; intended for navigation events. */
  flush: () => Promise<void>;
}

export function useAutosave({ documentId, content, debounceMs = 5000, enabled }: Args): ReturnShape {
  const [saveStatus, setSaveStatus] = useState<SaveStatus>('idle');
  const latestContentRef = useRef<unknown>(content);
  const lastSavedRef = useRef<string>('');           // JSON-stringified last persisted content
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const inflightRef = useRef<Promise<void> | null>(null);

  const doSave = useCallback(async (saveType: 'autosave' | 'manual') => {
    if (!enabled || !documentId) return;
    const current = latestContentRef.current ?? {};
    const serialized = JSON.stringify(current);
    if (serialized === lastSavedRef.current) {
      setSaveStatus('saved');
      return;
    }
    // Serialize concurrent saves.
    if (inflightRef.current) {
      try { await inflightRef.current; } catch { /* ignore */ }
    }
    const body: UpdateDocumentInput = { content: current, save_type: saveType };
    setSaveStatus('saving');
    const p = (async () => {
      try {
        await updateDocument(documentId, body);
        lastSavedRef.current = serialized;
        setSaveStatus('saved');
      } catch (err) {
        setSaveStatus('error');
        throw err;
      } finally {
        inflightRef.current = null;
      }
    })();
    inflightRef.current = p;
    return p;
  }, [documentId, enabled]);

  // Keep latestContentRef current.
  useEffect(() => {
    latestContentRef.current = content;
    if (!enabled) return;
    // Skip first render (initial content load, nothing to save).
    const serialized = JSON.stringify(content ?? {});
    if (lastSavedRef.current === '' || lastSavedRef.current === serialized) {
      lastSavedRef.current = serialized;
      return;
    }
    // Schedule debounced save.
    setSaveStatus('idle');
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => {
      void doSave('autosave');
    }, debounceMs);
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    };
  }, [content, debounceMs, enabled, doSave]);

  const forceManualSave = useCallback(async () => {
    if (timerRef.current) clearTimeout(timerRef.current);
    await doSave('manual');
  }, [doSave]);

  const flush = useCallback(async () => {
    if (timerRef.current) clearTimeout(timerRef.current);
    if (lastSavedRef.current === JSON.stringify(latestContentRef.current ?? {})) return;
    await doSave('autosave');
  }, [doSave]);

  // beforeunload — best-effort beacon (POST, server doesn't understand it
  // as PATCH; this is a placeholder for a future beacon-save endpoint).
  useEffect(() => {
    if (!enabled || !documentId) return;
    const handler = () => {
      if (lastSavedRef.current === JSON.stringify(latestContentRef.current ?? {})) return;
      beaconUpdate(documentId, { content: latestContentRef.current, save_type: 'autosave' });
    };
    window.addEventListener('beforeunload', handler);
    return () => window.removeEventListener('beforeunload', handler);
  }, [enabled, documentId]);

  // Flush on unmount (covers route change without explicit blocker hook).
  useEffect(() => {
    return () => {
      if (!enabled || !documentId) return;
      // Fire-and-forget.
      void flush();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return { saveStatus, forceManualSave, flush };
}
