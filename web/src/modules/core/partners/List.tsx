import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { fetchPartners } from "../../../api/partners";
import type { Partner } from "./types";

export function PartnerList() {
  const [kind, setKind] = useState<"all" | "person" | "organization">("all");
  const { data, isLoading } = useQuery({
    queryKey: ["partner", "list", kind],
    queryFn: () => fetchPartners({ kind: kind === "all" ? undefined : kind }),
  });
  return (
    <div className="p-6 space-y-4">
      <div className="flex justify-between items-center">
        <h1 className="text-2xl">Partners</h1>
        <Link to="/admin/partner/new" className="bg-blue-500 text-white px-4 py-2 rounded">+ Tambah</Link>
      </div>
      <select
        value={kind}
        onChange={(e) => setKind(e.target.value as "all" | "person" | "organization")}
        className="border p-2"
      >
        <option value="all">Semua</option>
        <option value="person">Person</option>
        <option value="organization">Organization</option>
      </select>
      {isLoading ? (
        <p>Loading...</p>
      ) : (
        <table className="w-full">
          <thead>
            <tr className="border-b">
              <th className="text-left p-2">Nama</th>
              <th className="text-left p-2">Kind</th>
              <th className="text-left p-2">Email</th>
              <th className="text-left p-2">Aktif</th>
            </tr>
          </thead>
          <tbody>
            {data?.map((p: Partner) => (
              <tr key={p.id} className="border-b hover:bg-gray-50">
                <td className="p-2">
                  <Link to={`/admin/partner/${p.id}`} className="text-blue-500">{p.name}</Link>
                </td>
                <td className="p-2">{p.kind}</td>
                <td className="p-2">{p.email || "—"}</td>
                <td className="p-2">{p.active ? "Ya" : "Tidak"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}
