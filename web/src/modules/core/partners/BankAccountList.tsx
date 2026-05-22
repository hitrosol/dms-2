import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { fetchBankAccounts, setDefaultBank, deleteBank } from "../../../api/partners";
import type { BankAccount } from "./types";

export function BankAccountList({ partnerId }: { partnerId: number }) {
  const qc = useQueryClient();
  const { data, isLoading } = useQuery({
    queryKey: ["partner", partnerId, "bank"],
    queryFn: () => fetchBankAccounts(partnerId),
  });
  const setDef = useMutation({
    mutationFn: (bankId: number) => setDefaultBank(partnerId, bankId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["partner", partnerId, "bank"] }),
  });
  const del = useMutation({
    mutationFn: (bankId: number) => deleteBank(partnerId, bankId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["partner", partnerId, "bank"] }),
  });

  if (isLoading) return <p>Loading...</p>;
  if (!data?.length) return <p className="text-gray-500">Belum ada rekening bank.</p>;
  return (
    <ul className="divide-y">
      {data.map((b: BankAccount) => (
        <li key={b.id} className="flex justify-between py-3">
          <div>
            <p className="font-semibold">{b.bank_name} — {b.account_no}</p>
            <p className="text-sm text-gray-600">a/n {b.holder_name}{b.label ? ` (${b.label})` : ""}</p>
            {b.is_default && <span className="text-xs bg-green-100 px-2 py-1 rounded">Default</span>}
          </div>
          <div className="flex gap-2 items-center">
            {!b.is_default && (
              <button onClick={() => setDef.mutate(b.id)} className="text-blue-500 text-sm">Set Default</button>
            )}
            <button onClick={() => del.mutate(b.id)} className="text-red-500 text-sm">Hapus</button>
          </div>
        </li>
      ))}
    </ul>
  );
}
