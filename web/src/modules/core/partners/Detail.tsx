import { useState } from "react";
import { useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { fetchPartner } from "../../../api/partners";
import { BankAccountList } from "./BankAccountList";
import { BankAccountForm } from "./BankAccountForm";
import { PartnerRolePanel } from "./RolePanel";
import type { Partner } from "./types";

type Tab = "identity" | "bank" | "role";

export function PartnerDetail() {
  const { id } = useParams<{ id: string }>();
  const partnerId = Number(id);
  const [tab, setTab] = useState<Tab>("identity");

  const { data: p, isLoading } = useQuery({
    queryKey: ["partner", partnerId],
    queryFn: () => fetchPartner(partnerId),
    enabled: !isNaN(partnerId),
  });
  if (isLoading || !p) return <p>Loading...</p>;

  return (
    <div className="max-w-4xl mx-auto p-6 space-y-4">
      <h1 className="text-2xl">
        {p.name} <span className="text-sm text-gray-500">({p.kind})</span>
      </h1>
      <div className="flex gap-2 border-b">
        {(["identity", "bank", "role"] as Tab[]).map((t) => (
          <button
            key={t}
            onClick={() => setTab(t)}
            className={"px-4 py-2 " + (tab === t ? "border-b-2 border-blue-500 font-bold" : "")}
          >
            {t === "identity" ? "Identitas" : t === "bank" ? "Bank" : "Role"}
          </button>
        ))}
      </div>
      {tab === "identity" && <Identity p={p} />}
      {tab === "bank" && (
        <div className="space-y-4">
          <BankAccountList partnerId={partnerId} />
          <details>
            <summary className="cursor-pointer">+ Tambah rekening bank</summary>
            <div className="pt-4"><BankAccountForm partnerId={partnerId} /></div>
          </details>
        </div>
      )}
      {tab === "role" && <PartnerRolePanel partnerId={partnerId} />}
    </div>
  );
}

function Identity({ p }: { p: Partner }) {
  return (
    <dl className="grid grid-cols-2 gap-y-2 gap-x-4">
      <dt className="font-semibold">Nama</dt><dd>{p.name}</dd>
      <dt className="font-semibold">Email</dt><dd>{p.email || "—"}</dd>
      <dt className="font-semibold">Telepon</dt><dd>{p.phone || "—"}</dd>
      <dt className="font-semibold">NPWP</dt><dd>{p.tax_id || "—"}</dd>
      {p.kind === "person" && (
        <>
          <dt className="font-semibold">NIK</dt><dd>{p.national_id || "—"}</dd>
          <dt className="font-semibold">Gender</dt><dd>{p.gender || "—"}</dd>
          <dt className="font-semibold">Tanggal Lahir</dt><dd>{p.birth_date || "—"}</dd>
        </>
      )}
      {p.kind === "organization" && (
        <>
          <dt className="font-semibold">Bentuk Hukum</dt><dd>{p.legal_form || "—"}</dd>
          <dt className="font-semibold">No. Registrasi</dt><dd>{p.registration_no || "—"}</dd>
        </>
      )}
    </dl>
  );
}
