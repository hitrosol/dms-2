import { api } from "./client";
import type { Partner, BankAccount, AttachedRole } from "../modules/core/partners/types";

export async function fetchPartners(
  params: { kind?: string; search?: string; active?: string } = {}
): Promise<Partner[]> {
  const qs = new URLSearchParams();
  if (params.kind) qs.set("kind", params.kind);
  if (params.search) qs.set("search", params.search);
  if (params.active !== undefined) qs.set("active", params.active);
  const query = qs.toString() ? `?${qs.toString()}` : "";
  return api<Partner[]>(`/partner${query}`);
}

export async function fetchPartner(id: number): Promise<Partner> {
  return api<Partner>(`/partner/${id}`);
}

export async function createPartner(data: unknown): Promise<Partner> {
  return api<Partner>("/partner", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

export async function fetchBankAccounts(partnerId: number): Promise<BankAccount[]> {
  return api<BankAccount[]>(`/partner/${partnerId}/bank-account`);
}

export async function createBank(
  partnerId: number,
  data: Partial<BankAccount> & { bank_name: string; account_no: string; holder_name: string }
): Promise<BankAccount> {
  return api<BankAccount>(`/partner/${partnerId}/bank-account`, {
    method: "POST",
    body: JSON.stringify(data),
  });
}

export async function deleteBank(partnerId: number, bankId: number): Promise<void> {
  return api<void>(`/partner/${partnerId}/bank-account/${bankId}`, {
    method: "DELETE",
  });
}

export async function setDefaultBank(partnerId: number, bankId: number): Promise<BankAccount> {
  return api<BankAccount>(`/partner/${partnerId}/bank-account/${bankId}/set-default`, {
    method: "POST",
  });
}

export async function fetchPartnerRoles(
  partnerId: number
): Promise<{ partner_id: number; roles: AttachedRole[] }> {
  return api<{ partner_id: number; roles: AttachedRole[] }>(`/partner/${partnerId}/role`);
}
