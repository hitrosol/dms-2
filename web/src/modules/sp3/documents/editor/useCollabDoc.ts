import { useEffect, useState } from 'react';
import { HocuspocusProvider, type HocuspocusProviderConfiguration } from '@hocuspocus/provider';
import * as Y from 'yjs';
import { loadDocument } from '@/api/sp3-document';

export type CollabStatus =
  | { status: 'loading' }
  | {
      status: 'ready';
      mode: 'editor' | 'viewer';
      doc: Y.Doc;
      provider: HocuspocusProvider;
      peers: Map<number, Record<string, unknown>>;
    }
  | { status: 'denied'; reason: string };

function base64ToBytes(b64: string): Uint8Array {
  if (!b64) return new Uint8Array(0);
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

export function useCollabDoc(docId: number): CollabStatus {
  const [state, setState] = useState<CollabStatus>({ status: 'loading' });

  useEffect(() => {
    let cancelled = false;
    let provider: HocuspocusProvider | null = null;
    let doc: Y.Doc | null = null;

    (async () => {
      try {
        const load = await loadDocument(docId);
        if (cancelled) return;
        doc = new Y.Doc();
        const bytes = base64ToBytes(load.yjs_state);
        if (bytes.length > 0) Y.applyUpdate(doc, bytes);

        const wsBase = (import.meta as unknown as { env: Record<string, string> }).env?.VITE_COLLAB_WS_URL
                    ?? `ws://${location.hostname}:1234`;
        // HocuspocusProvider has no `parameters` option — append the clientID
        // directly to the WebSocket URL so the sidecar auth handler can
        // extract it via requestParameters.get("clientId").
        const sep = wsBase.includes('?') ? '&' : '?';
        const wsUrl = `${wsBase}${sep}clientId=${doc.clientID}`;

        provider = new HocuspocusProvider({
          url: wsUrl,
          name: `doc-${docId}`,
          document: doc,
        } as HocuspocusProviderConfiguration);

        provider.on('authenticated', () => {
          if (!provider || !doc) return;
          const ctx = (provider as unknown as { authenticationContext?: { user?: { mode?: string } } }).authenticationContext;
          const mode: 'editor' | 'viewer' = ctx?.user?.mode === 'viewer' ? 'viewer' : 'editor';
          const peers = new Map(provider.awareness?.getStates() ?? []);
          setState({ status: 'ready', mode, doc, provider, peers });
        });

        provider.on('authenticationFailed', (e: { reason?: string }) => {
          setState({ status: 'denied', reason: e?.reason ?? 'unknown' });
        });

        provider.awareness?.on('change', () => {
          if (!provider) return;
          setState((prev) => {
            if (prev.status !== 'ready') return prev;
            return { ...prev, peers: new Map(provider!.awareness!.getStates()) };
          });
        });
      } catch (err: unknown) {
        if (!cancelled) {
          const msg = err instanceof Error ? err.message : String(err);
          setState({ status: 'denied', reason: msg });
        }
      }
    })();

    return () => {
      cancelled = true;
      provider?.destroy();
      doc?.destroy();
    };
  }, [docId]);

  return state;
}
