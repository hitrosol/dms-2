import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { toast } from 'sonner';
import { useCreateUser } from './api';
import { fetchPartners } from '@/api/partners';
import { ApiError } from '@/api/types';
import {
  Dialog, DialogContent, DialogDescription,
  DialogFooter, DialogHeader, DialogTitle, DialogTrigger,
} from '@/ui/dialog';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Button } from '@/ui/button';
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/ui/select';
import { ReactNode } from 'react';

interface Props {
  trigger: ReactNode;
}

export function CreateUserDialog({ trigger }: Props) {
  const [open, setOpen] = useState(false);
  const [partnerId, setPartnerId] = useState<string>('');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');

  const persons = useQuery({
    queryKey: ['partner', 'list', 'person'],
    queryFn: () => fetchPartners({ kind: 'person' }),
    enabled: open,
  });

  const createMut = useCreateUser();

  function reset() {
    setPartnerId('');
    setUsername('');
    setPassword('');
  }

  function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    const pid = Number(partnerId);
    if (!pid) { toast.error('Pilih partner (person) dulu.'); return; }
    if (username.length < 3) { toast.error('Username min 3 karakter.'); return; }
    if (password.length < 10) { toast.error('Password min 10 karakter.'); return; }
    createMut.mutate(
      { partner_id: pid, username, password },
      {
        onSuccess: (u) => {
          toast.success(`User "${u.username}" berhasil dibuat`);
          reset();
          setOpen(false);
        },
        onError: (err) => {
          const msg = err instanceof ApiError ? err.body.message : 'Gagal membuat user';
          toast.error(msg);
        },
      },
    );
  }

  return (
    <Dialog open={open} onOpenChange={(o) => { setOpen(o); if (!o) reset(); }}>
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>User Baru</DialogTitle>
          <DialogDescription>
            User dihubungkan ke partner (kind = person). Jika orangnya belum terdaftar sebagai partner, buat partner-nya dulu di /admin/partner.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={onSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <Label htmlFor="partner">Partner (person) <span className="text-destructive">*</span></Label>
            <Select value={partnerId} onValueChange={setPartnerId}>
              <SelectTrigger>
                <SelectValue placeholder={persons.isLoading ? 'Memuat...' : 'Pilih partner...'} />
              </SelectTrigger>
              <SelectContent>
                {(persons.data ?? []).map((p) => (
                  <SelectItem key={p.id} value={String(p.id)}>
                    {p.name} <span className="text-muted-foreground">#{p.id}</span>
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="username">Username <span className="text-destructive">*</span></Label>
            <Input
              id="username" value={username}
              onChange={(e) => setUsername(e.target.value)}
              required minLength={3} maxLength={64}
              pattern="[A-Za-z0-9_.]+"
              placeholder="andi.santoso"
            />
            <p className="text-xs text-muted-foreground">3-64 karakter, alphanumeric + underscore/dot.</p>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="password">Password awal <span className="text-destructive">*</span></Label>
            <Input
              id="password" type="password" value={password}
              onChange={(e) => setPassword(e.target.value)}
              required minLength={10}
            />
            <p className="text-xs text-muted-foreground">Min 10 karakter. User wajib ganti saat login pertama.</p>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
              Batal
            </Button>
            <Button type="submit" disabled={createMut.isPending}>
              {createMut.isPending ? 'Menyimpan...' : 'Simpan'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
