import { Lock } from 'lucide-react';

interface Props {
  userName: string;
  userColor?: string;
}

export function DiagramLockBanner({ userName, userColor }: Props) {
  return (
    <div
      className="flex items-center gap-2 text-xs px-3 py-1.5 border-b border-border bg-yellow-50 text-yellow-900"
      role="status"
    >
      <Lock className="w-3.5 h-3.5" />
      <span
        className="inline-block w-2 h-2 rounded-full"
        style={{ background: userColor ?? '#999' }}
      />
      <span>Sedang diedit oleh {userName}</span>
    </div>
  );
}
