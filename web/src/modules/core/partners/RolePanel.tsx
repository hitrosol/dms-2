import { useQuery } from "@tanstack/react-query";
import { fetchPartnerRoles } from "../../../api/partners";
import type { AttachedRole } from "./types";

export function PartnerRolePanel({ partnerId }: { partnerId: number }) {
  const { data, isLoading, error } = useQuery({
    queryKey: ["partner", partnerId, "role"],
    queryFn: () => fetchPartnerRoles(partnerId),
  });
  if (isLoading) return <p>Memuat role...</p>;
  if (error) return <p className="text-red-500">Gagal memuat role.</p>;
  if (!data?.roles?.length) {
    return (
      <div className="border-dashed border-2 p-6 text-center text-gray-500 rounded">
        Belum ada role yang terhubung dengan partner ini.
      </div>
    );
  }
  return (
    <div className="grid grid-cols-3 gap-3">
      {data.roles.map((r: AttachedRole) => (
        <a key={r.code} href={r.profile_url} className="border p-4 rounded hover:bg-gray-50 block">
          <h3 className="font-semibold">{r.label}</h3>
          <p className="text-xs text-gray-500">{r.code}</p>
        </a>
      ))}
    </div>
  );
}
