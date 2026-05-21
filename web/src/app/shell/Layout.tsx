import { useAuth } from '../auth/AuthContext';

export function Layout() {
  const { user, menus, logout } = useAuth();
  return (
    <div className="min-h-screen bg-slate-950 text-white p-6">
      <header className="flex justify-between mb-6">
        <h1>DMS Platform</h1>
        <button onClick={logout} className="px-3 py-1 bg-slate-800 rounded">Logout</button>
      </header>
      <pre className="text-xs opacity-60">user: {JSON.stringify(user)}</pre>
      <pre className="text-xs opacity-60">menus: {JSON.stringify(menus, null, 2)}</pre>
    </div>
  );
}
