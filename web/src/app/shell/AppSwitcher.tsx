import { useNavigate, useLocation } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';

export function AppSwitcher() {
  const { menus } = useAuth();
  const nav = useNavigate();
  const loc = useLocation();
  const apps = menus.filter((m) => m.is_app);

  return (
    <div className="w-14 bg-indigo-950 flex flex-col items-center py-2 gap-2">
      {apps.map((a) => {
        const appPrefix = '/' + (a.code.split('.')[1] ?? '');
        const active = loc.pathname.startsWith(appPrefix);
        return (
          <button
            key={a.code}
            title={a.label}
            onClick={() => {
              const firstLeaf = a.children?.find((c) => c.route);
              if (firstLeaf?.route) nav(firstLeaf.route);
            }}
            className={`w-9 h-9 rounded-lg flex items-center justify-center text-xs ${
              active ? 'bg-white/20 text-white' : 'bg-white/5 text-white/60 hover:bg-white/10'
            }`}
          >
            {a.icon ? a.icon[0].toUpperCase() : a.label[0]}
          </button>
        );
      })}
    </div>
  );
}
