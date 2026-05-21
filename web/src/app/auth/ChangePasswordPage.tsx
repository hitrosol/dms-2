import { FormEvent, useState } from 'react';
import { api } from '../../api/client';
import { ApiError } from '../../api/types';

export function ChangePasswordPage() {
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    if (next.length < 10) { setError('Password minimal 10 karakter'); return; }
    if (next !== confirm) { setError('Konfirmasi tidak cocok'); return; }
    setBusy(true);
    try {
      await api<void>('/auth/change-password', {
        method: 'POST', body: JSON.stringify({ current, new: next }),
      });
      // server revokes all sessions; reload to land on login screen
      window.location.href = '/';
    } catch (err) {
      if (err instanceof ApiError) setError(err.body.message);
      else setError('Gagal mengubah password');
      setBusy(false);
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center bg-slate-900 text-white">
      <form onSubmit={onSubmit} className="bg-slate-800 p-8 rounded-lg w-full max-w-sm space-y-3">
        <h1 className="text-xl font-semibold">Ubah Password</h1>
        <input className="w-full bg-slate-900 rounded px-3 py-2" type="password" placeholder="Password saat ini"
               value={current} onChange={(e) => setCurrent(e.target.value)} required />
        <input className="w-full bg-slate-900 rounded px-3 py-2" type="password" placeholder="Password baru (min 10)"
               value={next} onChange={(e) => setNext(e.target.value)} required />
        <input className="w-full bg-slate-900 rounded px-3 py-2" type="password" placeholder="Konfirmasi password baru"
               value={confirm} onChange={(e) => setConfirm(e.target.value)} required />
        {error && <div className="text-red-400 text-sm">{error}</div>}
        <button className="w-full bg-indigo-600 hover:bg-indigo-500 rounded py-2 font-medium disabled:opacity-50" disabled={busy}>
          {busy ? 'Memproses…' : 'Simpan'}
        </button>
      </form>
    </div>
  );
}
