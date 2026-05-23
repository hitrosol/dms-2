import { Avatar, AvatarFallback } from '@/ui/avatar';

interface Peer {
  clientId: number;
  name?: string;
  color?: string;
  mode?: 'editor' | 'viewer';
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
  const list: Peer[] = [];
  peers.forEach((value, clientId) => {
    const u = (value as { user?: { name?: string; color?: string; mode?: 'editor' | 'viewer' } })?.user;
    list.push({ clientId, name: u?.name, color: u?.color, mode: u?.mode });
  });
  if (list.length === 0) return null;

  return (
    <div className="flex -space-x-2">
      {list.map((p) => (
        <Avatar
          key={p.clientId}
          style={{ borderColor: p.color }}
          className="ring-2 ring-background h-7 w-7 border-2"
          title={`${p.name ?? 'Pengguna'} ${p.mode === 'editor' ? '(sedang edit)' : '(melihat)'}`}
        >
          <AvatarFallback className="text-xs">{initials(p.name)}</AvatarFallback>
        </Avatar>
      ))}
    </div>
  );
}
