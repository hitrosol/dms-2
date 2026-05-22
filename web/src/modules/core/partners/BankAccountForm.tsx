import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { createBank } from "../../../api/partners";

const Schema = z.object({
  bank_name: z.string().min(1).max(100),
  account_no: z.string().min(1).max(50),
  holder_name: z.string().min(1).max(255),
  label: z.string().max(50).optional(),
  is_default: z.boolean().default(false),
});
type FormData = z.infer<typeof Schema>;

export function BankAccountForm({ partnerId, onDone }: { partnerId: number; onDone?: () => void }) {
  const form = useForm<FormData>({ resolver: zodResolver(Schema) });
  const qc = useQueryClient();
  const create = useMutation({
    mutationFn: (d: FormData) => createBank(partnerId, d),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["partner", partnerId, "bank"] });
      form.reset();
      onDone?.();
    },
  });

  return (
    <form onSubmit={form.handleSubmit((d) => create.mutate(d))} className="space-y-3">
      <input {...form.register("bank_name")} placeholder="Nama Bank (BCA, Mandiri, BRI, ...)" className="border p-2 w-full" />
      <input {...form.register("account_no")} placeholder="No. Rekening" className="border p-2 w-full" />
      <input {...form.register("holder_name")} placeholder="Atas nama" className="border p-2 w-full" />
      <input {...form.register("label")} placeholder="Label (opsional, mis. gaji)" className="border p-2 w-full" />
      <label className="flex items-center gap-2">
        <input type="checkbox" {...form.register("is_default")} /> Jadikan default
      </label>
      <button type="submit" disabled={create.isPending} className="bg-blue-500 text-white px-4 py-2 rounded">
        Tambah Bank
      </button>
    </form>
  );
}
