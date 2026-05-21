import { Outlet } from 'react-router-dom';
import { AppSwitcher } from './AppSwitcher';
import { Sidebar } from './Sidebar';
import { Topbar } from './Topbar';

export function Layout() {
  return (
    <div className="min-h-screen flex bg-slate-950 text-white">
      <AppSwitcher />
      <div className="flex-1 flex flex-col">
        <Topbar />
        <div className="flex flex-1">
          <Sidebar />
          <main className="flex-1 p-6 overflow-auto">
            <Outlet />
          </main>
        </div>
      </div>
    </div>
  );
}
