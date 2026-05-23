import { FormEvent, useState } from 'react';
import { api } from '@/api/client';
import { ApiError } from '@/api/types';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Button } from '@/ui/button';
import { Alert, AlertDescription } from '@/ui/alert';
import { toast } from 'sonner';

interface Props {
  // When true, on success do a full reload to /. Used by the forced-flow
  // page since the server revokes the session and the user must re-login.
  // When false (in-app profile flow), show a toast and clear the form.
  forceReloadOnSuccess?: boolean;
}

export function ChangePasswordForm({ forceReloadOnSuccess = false }: Props) {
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
        method: 'POST',
        body: JSON.stringify({ current, new: next }),
      });
      if (forceReloadOnSuccess) {
        window.location.href = '/';
      } else {
        toast.success('Password berhasil diubah');
        setCurrent('');
        setNext('');
        setConfirm('');
        setBusy(false);
      }
    } catch (err) {
      if (err instanceof ApiError) setError(err.body.message);
      else setError('Gagal mengubah password');
      setBusy(false);
    }
  }

  return (
    <form onSubmit={onSubmit} className="space-y-4">
      <div className="space-y-2">
        <Label htmlFor="current">Password saat ini</Label>
        <Input
          id="current" type="password"
          value={current} onChange={(e) => setCurrent(e.target.value)}
          required autoFocus
        />
      </div>
      <div className="space-y-2">
        <Label htmlFor="new">Password baru</Label>
        <Input
          id="new" type="password"
          value={next} onChange={(e) => setNext(e.target.value)}
          required minLength={10}
        />
        <p className="text-xs text-muted-foreground">Minimal 10 karakter.</p>
      </div>
      <div className="space-y-2">
        <Label htmlFor="confirm">Konfirmasi password baru</Label>
        <Input
          id="confirm" type="password"
          value={confirm} onChange={(e) => setConfirm(e.target.value)}
          required
        />
      </div>
      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <Button type="submit" disabled={busy}>
        {busy ? 'Memproses...' : 'Simpan'}
      </Button>
    </form>
  );
}
