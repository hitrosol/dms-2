import { api } from './client';
import type { CurrentUser } from './types';

export async function getMe(): Promise<CurrentUser> {
  return api<CurrentUser>('/auth/me');
}
