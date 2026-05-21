import { useState } from 'react';
import { useAuth } from '../auth/AuthContext';

export function Topbar() {
  const { user, logout } = useAuth();
  const [open, setOpen] = useState(false);
  return (
    <header className="h-11 bg-slate-900 border-b border-white/5 px-4 flex items-center justify-between text-sm">
      <div className="text-white/70" />
      <div className="relative">
        <button
          onClick={() => setOpen((o) => !o)}
          className="flex items-center gap-2 hover:text-white"
        >
          <div className="w-7 h-7 rounded-full bg-indigo-600 flex items-center justify-center text-xs font-bold">
            {(user?.username ?? '?').slice(0, 2).toUpperCase()}
          </div>
          <span>{user?.username ?? 'Guest'} ▾</span>
        </button>
        {open && (
          <div className="absolute right-0 top-9 bg-slate-800 border border-white/10 rounded shadow-lg w-48">
            <button onClick={logout} className="w-full text-left px-3 py-2 hover:bg-white/5">
              Logout
            </button>
          </div>
        )}
      </div>
    </header>
  );
}
