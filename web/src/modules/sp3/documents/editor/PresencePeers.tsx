import { Avatar, AvatarFallback } from '@/ui/avatar';

interface Peer {
  userId: number;
  name?: string;
  color?: string;
  mode?: 'editor' | 'viewer';
  tabs: number;
}

interface Props {
  peers: Map<number, Record<string, unknown>>;
}

function initials(name?: string): string {
  if (!name) return '?';
  return name
    .split(/\s+/)
    .map((w) => w[0]?.toUpperCase() ?? '')
    .slice(0, 2)
    .join('');
}

export function PresencePeers({ peers }: Props) {
  // Dedupe awareness states by user.id — N tabs from one user collapse to a
  // single avatar. tabs > 1 surfaces as a hint in the tooltip.
  const byUser = new Map<number, Peer>();
  peers.forEach((value) => {
    const u = (value as { user?: { id?: number; name?: string; color?: string; mode?: 'editor' | 'viewer' } })?.user;
    if (u?.id == null) return;
    const existing = byUser.get(u.id);
    if (existing) {
      existing.tabs += 1;
      return;
    }
    byUser.set(u.id, { userId: u.id, name: u.name, color: u.color, mode: u.mode, tabs: 1 });
  });
  // Solo session — only the current user is connected. Don't bother showing
  // their own avatar (no one to be aware of).
  if (byUser.size <= 1) return null;

  return (
    <div className="flex -space-x-2">
      {Array.from(byUser.values()).map((p) => (
        <Avatar
          key={p.userId}
          style={{ borderColor: p.color }}
          className="ring-2 ring-background h-7 w-7 border-2"
          title={`${p.name ?? 'Pengguna'} ${p.mode === 'editor' ? '(sedang edit)' : '(melihat)'}${p.tabs > 1 ? ` — ${p.tabs} tab` : ''}`}
        >
          <AvatarFallback className="text-xs">{initials(p.name)}</AvatarFallback>
        </Avatar>
      ))}
    </div>
  );
}
