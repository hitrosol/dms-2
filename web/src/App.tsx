import { Suspense, lazy } from 'react';
import { Navigate, Route, Routes } from 'react-router-dom';
import { useAuth } from './app/auth/AuthContext';
import { LoginPage } from './app/auth/LoginPage';
import { ChangePasswordPage } from './app/auth/ChangePasswordPage';
import { ProfilePage } from './app/profile/ProfilePage';
import { Layout } from './app/shell/Layout';

const AdminModule = lazy(() => import('./modules/core'));
const Sp3Module = lazy(() => import('./modules/sp3'));

export default function App() {
  const { user, ready, menus, mustChangePassword } = useAuth();
  if (!ready) return <div className="p-8">Loading…</div>;
  const authenticated = menus.length > 0 || !!user;
  if (!authenticated) return <LoginPage />;
  if (mustChangePassword) return <ChangePasswordPage />;

  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<Navigate to="/sp3" replace />} />
        <Route path="/admin/*" element={
          <Suspense fallback={<div>Loading…</div>}><AdminModule /></Suspense>
        } />
        <Route path="/sp3/*" element={
          <Suspense fallback={<div>Loading…</div>}><Sp3Module /></Suspense>
        } />
        <Route path="/profile" element={<ProfilePage />} />
      </Route>
    </Routes>
  );
}
