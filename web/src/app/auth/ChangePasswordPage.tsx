import { FormEvent, useState } from 'react';
import { api } from '@/api/client';
import { ApiError } from '@/api/types';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/ui/card';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Button } from '@/ui/button';
import { Alert, AlertDescription } from '@/ui/alert';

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
        method: 'POST',
        body: JSON.stringify({ current, new: next }),
      });
      window.location.href = '/';
    } catch (err) {
      if (err instanceof ApiError) setError(err.body.message);
      else setError('Gagal mengubah password');
      setBusy(false);
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center bg-background p-4">
      <Card className="w-full max-w-sm shadow-md-soft">
        <CardHeader>
          <CardTitle className="text-2xl">Ubah Password</CardTitle>
          <CardDescription>Wajib ubah password sebelum melanjutkan.</CardDescription>
        </CardHeader>
        <CardContent>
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
            <Button type="submit" className="w-full" disabled={busy}>
              {busy ? 'Memproses...' : 'Simpan'}
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
