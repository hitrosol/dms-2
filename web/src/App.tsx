import { Suspense, lazy } from 'react';
import { Navigate, Route, Routes } from 'react-router-dom';
import { useAuth } from './app/auth/AuthContext';
import { LoginPage } from './app/auth/LoginPage';
import { Layout } from './app/shell/Layout';

const AdminModule = lazy(() => import('./modules/core'));

export default function App() {
  const { user, ready, menus } = useAuth();
  if (!ready) return <div className="p-8">Loading…</div>;

  const authenticated = menus.length > 0 || !!user;
  if (!authenticated) return <LoginPage />;

  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<Navigate to="/admin/users" replace />} />
        <Route path="/admin/*" element={
          <Suspense fallback={<div>Loading…</div>}>
            <AdminModule />
          </Suspense>
        } />
      </Route>
    </Routes>
  );
}
