import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/ui/card';
import { ChangePasswordForm } from './ChangePasswordForm';

/**
 * Forced-password-change page. Shown when the server reports
 * must_change_password=true and the user hasn't rotated yet. Full-screen
 * card outside the normal shell.
 *
 * The user-initiated password change lives in /profile (see ProfilePage),
 * which embeds the same ChangePasswordForm as a section.
 */
export function ChangePasswordPage() {
  return (
    <div className="min-h-screen flex items-center justify-center bg-background p-4">
      <Card className="w-full max-w-sm shadow-md-soft">
        <CardHeader>
          <CardTitle className="text-2xl">Ubah Password</CardTitle>
          <CardDescription>Wajib ubah password sebelum melanjutkan.</CardDescription>
        </CardHeader>
        <CardContent>
          <ChangePasswordForm forceReloadOnSuccess />
        </CardContent>
      </Card>
    </div>
  );
}
