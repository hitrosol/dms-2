import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { Link } from 'react-router-dom';
import { ChevronLeft } from 'lucide-react';
import { PartnerCreateSchema, type PartnerCreate, type PartnerKind } from './types';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Button } from '@/ui/button';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Textarea } from '@/ui/textarea';
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/ui/select';

export function PartnerForm({ onSubmit }: { onSubmit: (d: PartnerCreate) => Promise<void> }) {
  const [kind, setKind] = useState<PartnerKind | null>(null);
  if (!kind) {
    return (
      <PageContainer>
        <Link to="/admin/partner" className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
          <ChevronLeft className="w-4 h-4" /> Partner
        </Link>
        <PageHeader title="Partner Baru" subtitle="Pilih tipe partner terlebih dahulu." />
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 max-w-2xl">
          <Card
            className="p-6 cursor-pointer hover:border-primary hover:shadow-md-soft transition"
            onClick={() => setKind('person')}
          >
            <h3 className="font-medium">Person</h3>
            <p className="mt-1 text-sm text-muted-foreground">Individu dengan nama lengkap, NIK, gender, dsb.</p>
          </Card>
          <Card
            className="p-6 cursor-pointer hover:border-primary hover:shadow-md-soft transition"
            onClick={() => setKind('organization')}
          >
            <h3 className="font-medium">Organization</h3>
            <p className="mt-1 text-sm text-muted-foreground">Perusahaan, yayasan, koperasi, dsb.</p>
          </Card>
        </div>
      </PageContainer>
    );
  }
  return <FormFields kind={kind} onSubmit={onSubmit} onBack={() => setKind(null)} />;
}

function FormFields({
  kind, onSubmit, onBack,
}: { kind: PartnerKind; onSubmit: (d: PartnerCreate) => Promise<void>; onBack: () => void }) {
  const form = useForm<PartnerCreate>({
    resolver: zodResolver(PartnerCreateSchema),
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    defaultValues: { kind, active: true, lang: 'id', timezone: 'Asia/Jakarta' } as any,
  });
  const handleSub = form.handleSubmit(async (d) => { await onSubmit(d); });

  return (
    <PageContainer>
      <button onClick={onBack} className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
        <ChevronLeft className="w-4 h-4" /> Pilih tipe
      </button>
      <PageHeader
        title={`Partner Baru — ${kind === 'person' ? 'Person' : 'Organization'}`}
      />
      <Card className="p-6 max-w-xl">
        <form onSubmit={handleSub} className="space-y-4">
          <input type="hidden" {...form.register('kind')} value={kind} />

          <Field label="Nama" required error={form.formState.errors.name?.message}>
            <Input {...form.register('name')} />
          </Field>
          <Field label="Email" error={form.formState.errors.email?.message}>
            <Input type="email" {...form.register('email')} />
          </Field>
          <Field label="Telepon">
            <Input {...form.register('phone')} />
          </Field>
          <Field label="NPWP">
            <Input {...form.register('tax_id')} />
          </Field>
          <Field label="Catatan">
            <Textarea rows={3} {...form.register('notes')} />
          </Field>

          {kind === 'person' && (
            <fieldset className="border-t border-border pt-4 space-y-4">
              <legend className="text-xs uppercase tracking-wide text-muted-foreground font-semibold">Data Person</legend>
              <Field label="Gender">
                <Select onValueChange={(v) => form.setValue('person.gender' as never, v as never)}>
                  <SelectTrigger><SelectValue placeholder="—" /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="male">Pria</SelectItem>
                    <SelectItem value="female">Wanita</SelectItem>
                    <SelectItem value="other">Lainnya</SelectItem>
                  </SelectContent>
                </Select>
              </Field>
              <Field label="Tanggal Lahir">
                <Input type="date" {...form.register('person.birth_date')} />
              </Field>
              <Field label="Tempat Lahir">
                <Input {...form.register('person.birth_place')} />
              </Field>
              <Field label="NIK (16 digit)">
                <Input {...form.register('person.national_id')} />
              </Field>
            </fieldset>
          )}

          {kind === 'organization' && (
            <fieldset className="border-t border-border pt-4 space-y-4">
              <legend className="text-xs uppercase tracking-wide text-muted-foreground font-semibold">Data Organization</legend>
              <Field label="Bentuk Hukum">
                <Select onValueChange={(v) => form.setValue('organization.legal_form' as never, v as never)}>
                  <SelectTrigger><SelectValue placeholder="—" /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="PT">PT</SelectItem>
                    <SelectItem value="CV">CV</SelectItem>
                    <SelectItem value="Yayasan">Yayasan</SelectItem>
                    <SelectItem value="Koperasi">Koperasi</SelectItem>
                    <SelectItem value="UD">UD</SelectItem>
                  </SelectContent>
                </Select>
              </Field>
              <Field label="No. Registrasi / NIB">
                <Input {...form.register('organization.registration_no')} />
              </Field>
              <Field label="Tanggal Berdiri">
                <Input type="date" {...form.register('organization.established_at')} />
              </Field>
            </fieldset>
          )}

          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={onBack}>Batal</Button>
            <Button type="submit">Simpan</Button>
          </div>
        </form>
      </Card>
    </PageContainer>
  );
}

function Field({
  label, required, error, children,
}: { label: string; required?: boolean; error?: string; children: React.ReactNode }) {
  return (
    <div className="space-y-1.5">
      <Label>
        {label}{required && <span className="text-destructive ml-0.5">*</span>}
      </Label>
      {children}
      {error && <p className="text-xs text-destructive">{error}</p>}
    </div>
  );
}
