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
  myLockActive: boolean;
  acquire: () => void;
  release: () => void;
}

export function useDiagramLock(
  provider: HocuspocusProvider | null | undefined,
  diagramId: string | null,
): DiagramLockState {
  const [lockedByOther, setLockedByOther] = useState<PeerLock | null>(null);
  const [myLockActive, setMyLockActive] = useState(false);
  const idleTimerRef = useRef<number | null>(null);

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
    setMyLockActive(false);
  }

  function acquire() {
    if (!provider || !diagramId) return;
    const awareness = provider.awareness;
    if (!awareness) return;
    awareness.setLocalStateField(FIELD, diagramId);
    setMyLockActive(true);
    clearIdleTimer();
    idleTimerRef.current = window.setTimeout(() => release(), 30_000);
  }

  useEffect(() => {
    return () => { release(); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [provider, diagramId]);

  return { lockedByOther, myLockActive, acquire, release };
}
