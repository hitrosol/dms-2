import { z } from "zod";

const Address = z.object({
  line: z.string().max(500).optional(),
  city: z.string().max(100).optional(),
  province: z.string().max(100).optional(),
  postal_code: z.string().max(20).optional(),
  country_code: z.string().length(2).default("ID"),
});

const PersonFields = z.object({
  gender: z.enum(["male", "female", "other"]).optional(),
  birth_date: z.string().regex(/^\d{4}-\d{2}-\d{2}$/).optional(),
  birth_place: z.string().max(100).optional(),
  national_id: z.string().length(16).regex(/^\d+$/).optional(),
});

const OrgFields = z.object({
  legal_form: z.string().max(50).optional(),
  registration_no: z.string().max(100).optional(),
  established_at: z.string().regex(/^\d{4}-\d{2}-\d{2}$/).optional(),
  parent_id: z.number().int().positive().optional(),
});

const Universal = {
  name: z.string().min(2).max(255),
  display_name: z.string().max(255).optional(),
  email: z.string().email().optional(),
  phone: z.string().max(50).optional(),
  tax_id: z.string().max(50).optional(),
  website: z.string().url().optional(),
  notes: z.string().optional(),
  active: z.boolean().default(true),
  address: Address.optional(),
  lang: z.enum(["id", "en"]).default("id"),
  timezone: z.string().default("Asia/Jakarta"),
};

export const PartnerCreateSchema = z.discriminatedUnion("kind", [
  z.object({ kind: z.literal("person"), person: PersonFields.optional(), ...Universal }),
  z.object({ kind: z.literal("organization"), organization: OrgFields.optional(), ...Universal }),
]);
export type PartnerCreate = z.infer<typeof PartnerCreateSchema>;
export type PartnerKind = "person" | "organization";

export interface Partner {
  id: number;
  kind: PartnerKind;
  name: string;
  display_name?: string | null;
  email?: string | null;
  phone?: string | null;
  tax_id?: string | null;
  website?: string | null;
  notes?: string | null;
  active: boolean;
  address_line?: string | null;
  city?: string | null;
  province?: string | null;
  postal_code?: string | null;
  country_code?: string | null;
  gender?: string | null;
  birth_date?: string | null;
  birth_place?: string | null;
  national_id?: string | null;
  legal_form?: string | null;
  registration_no?: string | null;
  established_at?: string | null;
  parent_id?: number | null;
  lang: string;
  timezone: string;
  created_at: string;
  updated_at: string;
}

export interface BankAccount {
  id: number;
  partner_id: number;
  bank_name: string;
  account_no: string;
  holder_name: string;
  label?: string | null;
  is_default: boolean;
  active: boolean;
}

export interface AttachedRole {
  code: string;
  label: string;
  profile_url: string;
  icon: string;
}
