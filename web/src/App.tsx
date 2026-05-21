import { useAuth } from './app/auth/AuthContext';
import { LoginPage } from './app/auth/LoginPage';
import { Layout } from './app/shell/Layout';

export default function App() {
  const { user, ready, menus } = useAuth();
  if (!ready) return <div className="p-8">Loading…</div>;
  if (!user && menus.length === 0) return <LoginPage />;
  return <Layout />;
}
