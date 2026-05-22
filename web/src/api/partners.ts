import { api } from "./client";
import type { Partner, AttachedRole } from "../modules/core/partners/types";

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

export async function fetchPartnerRoles(
  partnerId: number
): Promise<{ partner_id: number; roles: AttachedRole[] }> {
  return api<{ partner_id: number; roles: AttachedRole[] }>(`/partner/${partnerId}/role`);
}
