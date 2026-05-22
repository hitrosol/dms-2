import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { PartnerCreateSchema, type PartnerCreate, type PartnerKind } from "./types";

export function PartnerForm({ onSubmit }: { onSubmit: (d: PartnerCreate) => Promise<void> }) {
  const [kind, setKind] = useState<PartnerKind | null>(null);
  if (!kind) {
    return (
      <div className="space-y-4 p-6">
        <h2 className="text-xl font-bold">Pilih tipe Partner</h2>
        <div className="flex gap-4">
          <button onClick={() => setKind("person")} className="border p-6 rounded hover:bg-gray-50">
            Person (individu)
          </button>
          <button onClick={() => setKind("organization")} className="border p-6 rounded hover:bg-gray-50">
            Organization (perusahaan/yayasan)
          </button>
        </div>
      </div>
    );
  }
  return <FormFields kind={kind} onSubmit={onSubmit} />;
}

function FormFields({ kind, onSubmit }: { kind: PartnerKind; onSubmit: (d: PartnerCreate) => Promise<void> }) {
  const form = useForm<PartnerCreate>({
    resolver: zodResolver(PartnerCreateSchema),
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    defaultValues: { kind, active: true, lang: "id", timezone: "Asia/Jakarta" } as any,
  });
  const onSub = form.handleSubmit(async (d) => { await onSubmit(d); });

  return (
    <form onSubmit={onSub} className="space-y-4 p-6 max-w-2xl">
      <input type="hidden" {...form.register("kind")} value={kind} />

      <Field label="Nama" error={form.formState.errors.name?.message}>
        <input {...form.register("name")} className="border p-2 w-full" />
      </Field>
      <Field label="Email" error={form.formState.errors.email?.message}>
        <input type="email" {...form.register("email")} className="border p-2 w-full" />
      </Field>
      <Field label="Telepon"><input {...form.register("phone")} className="border p-2 w-full" /></Field>
      <Field label="NPWP"><input {...form.register("tax_id")} className="border p-2 w-full" /></Field>

      {kind === "person" && (
        <fieldset className="border p-4 space-y-2">
          <legend className="font-semibold">Data Person</legend>
          <Field label="Gender">
            <select {...form.register("person.gender")} className="border p-2 w-full">
              <option value="">-</option>
              <option value="male">Pria</option>
              <option value="female">Wanita</option>
              <option value="other">Lainnya</option>
            </select>
          </Field>
          <Field label="Tanggal Lahir"><input type="date" {...form.register("person.birth_date")} className="border p-2 w-full" /></Field>
          <Field label="Tempat Lahir"><input {...form.register("person.birth_place")} className="border p-2 w-full" /></Field>
          <Field label="NIK (16 digit)"><input {...form.register("person.national_id")} className="border p-2 w-full" /></Field>
        </fieldset>
      )}

      {kind === "organization" && (
        <fieldset className="border p-4 space-y-2">
          <legend className="font-semibold">Data Organization</legend>
          <Field label="Bentuk Hukum">
            <select {...form.register("organization.legal_form")} className="border p-2 w-full">
              <option value="">-</option>
              <option value="PT">PT</option><option value="CV">CV</option>
              <option value="Yayasan">Yayasan</option><option value="Koperasi">Koperasi</option>
              <option value="UD">UD</option>
            </select>
          </Field>
          <Field label="No. Registrasi / NIB"><input {...form.register("organization.registration_no")} className="border p-2 w-full" /></Field>
          <Field label="Tanggal Berdiri"><input type="date" {...form.register("organization.established_at")} className="border p-2 w-full" /></Field>
        </fieldset>
      )}

      <button type="submit" className="bg-blue-500 text-white px-6 py-2 rounded">Simpan</button>
    </form>
  );
}

function Field({ label, error, children }: { label: string; error?: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="block text-sm font-medium mb-1">{label}</label>
      {children}
      {error && <p className="text-red-500 text-sm mt-1">{error}</p>}
    </div>
  );
}
