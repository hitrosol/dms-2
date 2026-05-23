// Stub — implemented in Task 9.

import { UserMenu } from './UserMenu';

export function Sp3Sidebar() {
  return (
    <aside className="w-64 bg-card border-r border-border flex flex-col shrink-0">
      <div className="flex-1 p-4 text-sm text-muted-foreground italic">
        Sp3Sidebar — coming in Task 9
      </div>
      <UserMenu />
    </aside>
  );
}
