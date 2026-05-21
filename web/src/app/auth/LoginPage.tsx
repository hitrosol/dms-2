import { FormEvent, useState } from 'react';
import { useAuth } from './AuthContext';
import { ApiError } from '../../api/types';

export function LoginPage() {
  const { login } = useAuth();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await login(username, password);
    } catch (err) {
      if (err instanceof ApiError) setError(err.body.message);
      else setError('Login failed');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center bg-slate-900 text-white">
      <form onSubmit={onSubmit} className="bg-slate-800 p-8 rounded-lg w-full max-w-sm space-y-3">
        <h1 className="text-xl font-semibold">Selamat Datang</h1>
        <p className="text-sm text-slate-400">Masuk ke akun Anda</p>
        <input
          className="w-full bg-slate-900 border border-slate-700 rounded px-3 py-2"
          placeholder="Username"
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          required
          autoFocus
        />
        <input
          className="w-full bg-slate-900 border border-slate-700 rounded px-3 py-2"
          type="password"
          placeholder="Password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          required
        />
        {error && <div className="text-red-400 text-sm">{error}</div>}
        <button
          className="w-full bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 rounded py-2 font-medium"
          disabled={busy}
        >
          {busy ? 'Memproses...' : 'Masuk'}
        </button>
      </form>
    </div>
  );
}
