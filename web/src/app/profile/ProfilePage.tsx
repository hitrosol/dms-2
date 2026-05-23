import { useAuth } from '../auth/AuthContext';
import { ChangePasswordForm } from '../auth/ChangePasswordForm';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';

export function ProfilePage() {
  const { user } = useAuth();

  return (
    <PageContainer>
      <PageHeader
        title="Profil"
        subtitle="Informasi akun dan pengaturan personal."
      />

      <Card className="p-6 max-w-xl">
        <h2 className="text-lg font-semibold mb-4">Info Akun</h2>
        <dl className="grid grid-cols-1 sm:grid-cols-[140px_1fr] gap-y-3 gap-x-4 text-sm">
          <dt className="text-muted-foreground">Username</dt>
          <dd className="font-medium">{user?.username ?? '—'}</dd>
          <dt className="text-muted-foreground">User ID</dt>
          <dd className="font-mono text-xs text-muted-foreground">#{user?.id ?? '—'}</dd>
        </dl>
      </Card>

      <Card className="p-6 max-w-xl">
        <h2 className="text-lg font-semibold mb-1">Ubah Password</h2>
        <p className="text-sm text-muted-foreground mb-4">
          Setelah password berhasil diubah, sesi tetap aktif.
        </p>
        <ChangePasswordForm />
      </Card>
    </PageContainer>
  );
}
