import { useEffect, useRef, useState } from 'react';
import type { HocuspocusProvider } from '@hocuspocus/provider';

const FIELD = 'editingDiagramId';

export interface PeerLock {
  clientId: number;
  userName: string;
  userColor?: string;
}

export interface DiagramLockState {
  lockedByOther: PeerLock | null;
  acquire: () => void;
  release: () => void;
}

export function useDiagramLock(
  provider: HocuspocusProvider | null | undefined,
  diagramId: string | null,
): DiagramLockState {
  const [lockedByOther, setLockedByOther] = useState<PeerLock | null>(null);
  const idleTimerRef = useRef<number | null>(null);
  const lastBroadcastRef = useRef(0);

  useEffect(() => {
    if (!provider || !diagramId) return;
    const awareness = provider.awareness;
    if (!awareness) return;

    function recompute() {
      if (!awareness) return;
      let other: PeerLock | null = null;
      awareness.getStates().forEach((state, clientId) => {
        if (clientId === awareness.clientID) return;
        const s = state as Record<string, unknown>;
        if (s[FIELD] === diagramId) {
          const user = (s.user as { name?: string; color?: string } | undefined) ?? {};
          other = { clientId, userName: user.name ?? 'Pengguna lain', userColor: user.color };
        }
      });
      setLockedByOther(other);
    }

    recompute();
    awareness.on('change', recompute);
    return () => { awareness.off('change', recompute); };
  }, [provider, diagramId]);

  function clearIdleTimer() {
    if (idleTimerRef.current !== null) {
      window.clearTimeout(idleTimerRef.current);
      idleTimerRef.current = null;
    }
  }

  function release() {
    clearIdleTimer();
    const awareness = provider?.awareness;
    if (awareness) awareness.setLocalStateField(FIELD, null);
    // Reset broadcast timestamp so the next acquire() fires immediately,
    // not throttled by the 5s window from this just-ended session.
    lastBroadcastRef.current = 0;
  }

  function acquire() {
    if (!provider || !diagramId) return;
    const awareness = provider.awareness;
    if (!awareness) return;
    // Throttle awareness broadcasts to once per 5s. Idle timer keeps re-arming
    // locally, but only re-broadcast when we haven't recently — keeps peers
    // updated without flooding the channel during rapid-typing edits.
    const now = Date.now();
    if (now - lastBroadcastRef.current > 5000) {
      awareness.setLocalStateField(FIELD, diagramId);
      lastBroadcastRef.current = now;
    }
    clearIdleTimer();
    idleTimerRef.current = window.setTimeout(() => release(), 30_000);
  }

  useEffect(() => {
    return () => { release(); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [provider, diagramId]);

  return { lockedByOther, acquire, release };
}
