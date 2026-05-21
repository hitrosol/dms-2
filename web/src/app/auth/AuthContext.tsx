import { createContext, ReactNode, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { api } from '../../api/client';
import { CurrentUser, MenuNode } from '../../api/types';

type LoginResponse = { user_id: number; must_change_password: boolean };

type AuthState = {
  user: CurrentUser | null;
  menus: MenuNode[];
  mustChangePassword: boolean;
  ready: boolean;
};

type AuthApi = AuthState & {
  login(username: string, password: string): Promise<void>;
  logout(): Promise<void>;
  refreshMenus(): Promise<void>;
};

const Ctx = createContext<AuthApi | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AuthState>({
    user: null, menus: [], mustChangePassword: false, ready: false,
  });

  const refreshMenus = useCallback(async () => {
    try {
      const menus = await api<MenuNode[]>('/menus/me');
      setState((s) => ({ ...s, menus }));
    } catch {
      // ignore; menus will be empty
    }
  }, []);

  useEffect(() => {
    // optimistic: try to fetch menus; if it works we're authenticated
    (async () => {
      try {
        const menus = await api<MenuNode[]>('/menus/me');
        setState({ user: null, menus, mustChangePassword: false, ready: true });
      } catch {
        setState((s) => ({ ...s, ready: true }));
      }
    })();
  }, []);

  const login = useCallback(async (username: string, password: string) => {
    const res = await api<LoginResponse>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    });
    await refreshMenus();
    setState((s) => ({
      ...s,
      user: { id: res.user_id, username },
      mustChangePassword: res.must_change_password,
    }));
  }, [refreshMenus]);

  const logout = useCallback(async () => {
    await api<void>('/auth/logout', { method: 'POST' });
    setState({ user: null, menus: [], mustChangePassword: false, ready: true });
  }, []);

  const value = useMemo(() => ({ ...state, login, logout, refreshMenus }), [state, login, logout, refreshMenus]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthApi {
  const v = useContext(Ctx);
  if (!v) throw new Error('useAuth outside AuthProvider');
  return v;
}
