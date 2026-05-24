import { Badge } from '@/ui/badge';
import { Loader2, Eye, AlertCircle } from 'lucide-react';

interface Props {
  status: 'loading' | 'ready' | 'denied';
  mode?: 'editor' | 'viewer';
  peerCount?: number;
  reason?: string;
}

export function CollabStatusPill({ status, mode, peerCount = 0, reason }: Props) {
  if (status === 'loading') {
    return (
      <Badge variant="secondary">
        <Loader2 className="h-3 w-3 mr-1 animate-spin" /> Memuat…
      </Badge>
    );
  }
  if (status === 'denied') {
    return (
      <Badge variant="destructive">
        <AlertCircle className="h-3 w-3 mr-1" /> {reason ?? 'Akses ditolak'}
      </Badge>
    );
  }
  if (mode === 'viewer') {
    return (
      <Badge variant="outline">
        <Eye className="h-3 w-3 mr-1" /> Melihat ({peerCount} aktif)
      </Badge>
    );
  }
  // Solo session — no one else is here, nothing to announce.
  if (peerCount <= 1) return null;
  return <Badge variant="secondary">{peerCount}</Badge>;
}
