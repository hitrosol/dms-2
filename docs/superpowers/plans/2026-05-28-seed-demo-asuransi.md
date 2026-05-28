# Seed Demo Data (Asuransi) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A new idempotent `cmd/seed-demo` command (+ `make seed-demo`) that wipes-and-seeds realistic insurance-industry demo data — 10 users, 1 workspace with 3 teams, and 12 documents (3 types × 4) with TipTap bodies, embedded Mermaid diagrams, and a natural workflow/audit trail.

**Architecture:** Reuse the real `document.Service` (same wiring as `module.go`) so every document flows through authentic service code: `Create` emits `doc.create` audit, body is seeded via the Hocuspocus sidecar (`codec.Seed` → insert into `sp3_document_yjs_update`), FTS is synced via `SearchSync.SyncFromBodyJSON`, and non-draft documents are driven through `TransitionDoc` (which writes snapshots, allocates document numbers, and emits `workflow.transition` audit). Users/workspace/teams/members/roles are created with direct SQL + core repos (the `seed-e2e` pattern). Actor identity per service call is injected via `auth.WithUser(ctx, actorID)` so audit and snapshot authorship are correct.

**Tech Stack:** Go, pgx/v5, existing `dms-2` packages (`document`, `workspace`, `audit`, `email`, `partner`, `user`, `group`, `crypto`, `db`, `config`, `auth`). Requires Postgres + Hocuspocus sidecar running.

**Verification:** Manual (run + UI check), consistent with `cmd/seed-e2e` which has no automated tests. No unit tests are added for the seed command.

---

## Prerequisites / runtime contract

The command calls the sidecar for body seeding and workflow materialization, so it needs these env vars (same as the server):
- `DATABASE_URL`
- `COLLAB_MATERIALIZE_URL` (default `http://localhost:1235`) and `COLLAB_INTERNAL_TOKEN`

Run order (documented in Task 6): `docker compose down` → `docker compose up -d postgres` → `make migrate` → `make seed` → **start sidecar** → `make seed-demo`.

## File Structure

- Create `cmd/seed-demo/main.go` — entrypoint: load config, connect DB, wire services, run phases in order, log summary.
- Create `cmd/seed-demo/identity.go` — users/partners/groups + workspace/teams/members/roles (direct SQL + core repos). Exposes the seeded user IDs by username and the workspace ID.
- Create `cmd/seed-demo/tiptap.go` — TipTap JSON node builders (heading/paragraph/bullet/ordered list/table/diagram) + Mermaid sources.
- Create `cmd/seed-demo/content.go` — the 12 document definitions (title, type, target status, creator, body built via `tiptap.go`).
- Create `cmd/seed-demo/documents.go` — per-document: create via service, stamp `created_by`, seed body, sync FTS, drive transitions.
- Modify `Makefile` — add `seed-demo` target.

## Shared types (defined in `identity.go` / `content.go`)

```go
// identity.go
type demoUser struct {
	Username   string
	Name       string
	Email      string
	Gender     string // "male" | "female"
	City       string
	Role       string // workspace role: "admin_sp3" | "approver" | "reviewer" | "drafter"
	Team       string // "Pemasaran" | "Underwriting" | "Klaim"
	Superadmin bool   // also added to core.superadmin group
}

// seeded is the handoff between identity seeding and document seeding.
type seeded struct {
	WorkspaceID int64
	UserIDs     map[string]int64 // username -> core_user.id
}
```

```go
// content.go
type demoDoc struct {
	Title        string
	Type         string          // "sop" | "kebijakan" | "juknis"
	Creator      string          // drafter username (created_by + draft->in_review actor)
	TargetStatus string          // "draft" | "in_review" | "pending_approval" | "approved"
	Body         json.RawMessage // built via tiptap.go helpers
}
```

The fixed roster (used verbatim):

| Username | Name | Role | Team | Superadmin |
|---|---|---|---|---|
| budi.santoso | Budi Santoso | admin_sp3 | Underwriting | yes |
| siti.rahmawati | Siti Rahmawati | approver | Klaim | no |
| agus.wijaya | Agus Wijaya | approver | Underwriting | no |
| dewi.lestari | Dewi Lestari | reviewer | Pemasaran | no |
| rudi.hartono | Rudi Hartono | reviewer | Klaim | no |
| maya.putri | Maya Putri | drafter | Pemasaran | no |
| fajar.nugroho | Fajar Nugroho | drafter | Underwriting | no |
| rina.kusuma | Rina Kusuma | drafter | Klaim | no |
| eko.prasetyo | Eko Prasetyo | drafter | Pemasaran | no |
| lina.marlina | Lina Marlina | drafter | Underwriting | no |

Password for all: `demo12345`. Reviewer actor for transitions = `dewi.lestari`; approver actor = `siti.rahmawati`.

Document roster (12), with mermaid flag noted:

| Type | Title | Creator | TargetStatus | Mermaid |
|---|---|---|---|---|
| sop | Akuisisi Nasabah Baru | maya.putri | approved | yes (sales funnel) |
| sop | Follow-up Prospek | eko.prasetyo | pending_approval | no |
| sop | Proses Klaim Asuransi | rina.kusuma | draft | yes (claim flow) |
| sop | Underwriting Polis | fajar.nugroho | draft | no |
| kebijakan | Perlindungan Data Nasabah | lina.marlina | approved | no |
| kebijakan | Anti-Fraud Klaim | rina.kusuma | in_review | no |
| kebijakan | Komisi Agen | maya.putri | draft | no |
| kebijakan | Retensi Dokumen Polis | fajar.nugroho | draft | no |
| juknis | Pengisian Form SPAJ | eko.prasetyo | approved | no |
| juknis | Verifikasi Dokumen Klaim | rina.kusuma | pending_approval | no |
| juknis | Penggunaan Aplikasi Agen | maya.putri | draft | no |
| juknis | Perhitungan Premi | lina.marlina | draft | yes (premium calc) |

---

### Task 1: TipTap node builders + Mermaid sources (`tiptap.go`)

**Files:**
- Create: `cmd/seed-demo/tiptap.go`

- [ ] **Step 1: Write the builders**

```go
package main

import "encoding/json"

type node map[string]any

func textNode(s string) node { return node{"type": "text", "text": s} }

func boldText(s string) node {
	return node{"type": "text", "text": s, "marks": []any{node{"type": "bold"}}}
}

func heading(level int, text string) node {
	return node{"type": "heading", "attrs": node{"level": level},
		"content": []any{textNode(text)}}
}

func para(parts ...node) node {
	c := make([]any, 0, len(parts))
	for _, p := range parts {
		c = append(c, p)
	}
	return node{"type": "paragraph", "content": c}
}

func paraText(s string) node { return para(textNode(s)) }

func listItem(text string) node {
	return node{"type": "listItem", "content": []any{paraText(text)}}
}

func bulletList(items ...string) node {
	c := make([]any, 0, len(items))
	for _, it := range items {
		c = append(c, listItem(it))
	}
	return node{"type": "bulletList", "content": c}
}

func orderedList(items ...string) node {
	c := make([]any, 0, len(items))
	for _, it := range items {
		c = append(c, listItem(it))
	}
	return node{"type": "orderedList", "attrs": node{"start": 1}, "content": c}
}

// tableCell / tableHeader wrap a single paragraph (TipTap requires block content).
func tableCell(text string) node {
	return node{"type": "tableCell", "content": []any{paraText(text)}}
}
func tableHeaderCell(text string) node {
	return node{"type": "tableHeader", "content": []any{paraText(text)}}
}
func tableRow(cells ...node) node {
	c := make([]any, 0, len(cells))
	for _, cell := range cells {
		c = append(c, cell)
	}
	return node{"type": "tableRow", "content": c}
}
func table(rows ...node) node {
	c := make([]any, 0, len(rows))
	for _, r := range rows {
		c = append(c, r)
	}
	return node{"type": "table", "content": c}
}

// diagram builds a Mermaid diagram block. diagramId is deterministic so re-seeds
// produce identical content (the editor's uniq plugin only rewrites duplicates).
func mermaid(id, source string) node {
	return node{"type": "diagram", "attrs": node{
		"diagramId": id, "kind": "mermaid", "source": source,
		"version": 1, "width": nil, "align": "left", "preview": "",
	}}
}

// doc assembles top-level blocks into a TipTap document and marshals to JSON.
func doc(blocks ...node) json.RawMessage {
	c := make([]any, 0, len(blocks))
	for _, b := range blocks {
		c = append(c, b)
	}
	raw, err := json.Marshal(node{"type": "doc", "content": c})
	if err != nil {
		panic(err) // builders are static; a marshal error is a programming bug
	}
	return raw
}
```

- [ ] **Step 2: Add the three Mermaid sources as constants**

```go
const mermaidSalesFunnel = `flowchart TD
  A[Prospek Masuk] --> B[Kualifikasi Kebutuhan]
  B --> C[Penawaran Produk]
  C --> D{Tertarik?}
  D -->|Ya| E[Pengisian SPAJ]
  D -->|Tidak| F[Nurturing / Follow-up]
  E --> G[Underwriting]
  G --> H[Polis Terbit]`

const mermaidClaimFlow = `flowchart TD
  A[Nasabah Ajukan Klaim] --> B[Verifikasi Dokumen]
  B --> C{Dokumen Lengkap?}
  C -->|Tidak| D[Minta Kelengkapan]
  D --> B
  C -->|Ya| E[Investigasi & Penilaian]
  E --> F{Klaim Valid?}
  F -->|Tidak| G[Penolakan + Notifikasi]
  F -->|Ya| H[Persetujuan Pembayaran]
  H --> I[Transfer ke Nasabah]`

const mermaidPremiumCalc = `flowchart TD
  A[Input Data Tertanggung] --> B[Tentukan Kelas Risiko]
  B --> C[Ambil Tarif Dasar]
  C --> D[Faktor Usia & Kesehatan]
  D --> E[Faktor Masa Pertanggungan]
  E --> F[Hitung Premi Tahunan]
  F --> G[Tambah Biaya Polis & Admin]
  G --> H[Premi Final]`
```

- [ ] **Step 3: Build to verify it compiles**

Run: `go build ./cmd/seed-demo/`
Expected: FAIL — `main.go`, `content.go`, etc. not yet created (undefined `main`). That's fine at this stage; full build is verified in Task 5. To check this file in isolation, proceed to Task 2/3 first, then build.

- [ ] **Step 4: Commit**

```bash
git add cmd/seed-demo/tiptap.go
git commit -m "feat(seed-demo): tiptap node builders + mermaid sources"
```

---

### Task 2: Document content (`content.go`)

**Files:**
- Create: `cmd/seed-demo/content.go`

Author realistic insurance-domain prose using the Task 1 builders. Follow the per-type section structure from the spec:
- **SOP** H2 sections: Tujuan, Ruang Lingkup, Definisi, Prosedur (orderedList; mermaid where flagged), Dokumen Terkait.
- **Kebijakan** H2 sections: Dasar Kebijakan, Ruang Lingkup, Pernyataan Kebijakan (bulletList), Tanggung Jawab, Sanksi.
- **Juknis** H2 sections: Pendahuluan, Persiapan, Langkah-langkah (orderedList; mermaid where flagged), Catatan Penting.

- [ ] **Step 1: Define the document list with two fully-worked examples + the remaining ten**

The two worked examples below lock the pattern (one SOP-with-mermaid, one kebijakan). Author the other ten in the same style with genuine domain prose (no lorem ipsum). The Perhitungan Premi juknis MUST include a `table(...)` rate table to exercise the table node.

```go
package main

import "encoding/json"

func demoDocs() []demoDoc {
	return []demoDoc{
		// ---- SOP: Proses Klaim Asuransi (draft, mermaid claim flow) ----
		{
			Title: "Proses Klaim Asuransi", Type: "sop",
			Creator: "rina.kusuma", TargetStatus: "draft",
			Body: doc(
				heading(1, "SOP Proses Klaim Asuransi"),
				heading(2, "Tujuan"),
				paraText("Memastikan setiap pengajuan klaim nasabah diproses secara akurat, adil, dan tepat waktu sesuai ketentuan polis."),
				heading(2, "Ruang Lingkup"),
				paraText("Berlaku untuk seluruh klaim produk asuransi jiwa dan kesehatan yang diajukan melalui kantor cabang maupun aplikasi agen."),
				heading(2, "Definisi"),
				bulletList(
					"Klaim: tuntutan resmi nasabah atas manfaat yang dijamin polis.",
					"Tertanggung: pihak yang atas dirinya pertanggungan diberikan.",
					"Surveyor: petugas yang melakukan investigasi atas klaim tertentu.",
				),
				heading(2, "Prosedur"),
				mermaid("demo-claim-flow", mermaidClaimFlow),
				orderedList(
					"Nasabah mengajukan klaim beserta dokumen pendukung.",
					"Petugas klaim memverifikasi kelengkapan dokumen dalam 1x24 jam.",
					"Bila dokumen kurang, petugas meminta kelengkapan kepada nasabah.",
					"Tim penilai melakukan investigasi dan penilaian klaim.",
					"Klaim yang valid diteruskan untuk persetujuan pembayaran.",
					"Dana manfaat ditransfer ke rekening nasabah maksimal 14 hari kerja.",
				),
				heading(2, "Dokumen Terkait"),
				bulletList(
					"Formulir Pengajuan Klaim",
					"Juknis Verifikasi Dokumen Klaim",
					"Kebijakan Anti-Fraud Klaim",
				),
			),
		},

		// ---- Kebijakan: Perlindungan Data Nasabah (approved) ----
		{
			Title: "Perlindungan Data Nasabah", Type: "kebijakan",
			Creator: "lina.marlina", TargetStatus: "approved",
			Body: doc(
				heading(1, "Kebijakan Perlindungan Data Nasabah"),
				heading(2, "Dasar Kebijakan"),
				paraText("Kebijakan ini disusun berdasarkan peraturan perlindungan data pribadi yang berlaku dan komitmen perusahaan menjaga kerahasiaan nasabah."),
				heading(2, "Ruang Lingkup"),
				paraText("Mencakup seluruh data pribadi nasabah yang dikumpulkan, disimpan, dan diproses oleh seluruh unit kerja."),
				heading(2, "Pernyataan Kebijakan"),
				bulletList(
					"Data nasabah hanya digunakan untuk tujuan yang sah dan telah disetujui.",
					"Akses data dibatasi berdasarkan prinsip kebutuhan (need-to-know).",
					"Setiap kebocoran data wajib dilaporkan dalam 1x24 jam.",
				),
				heading(2, "Tanggung Jawab"),
				paraText("Seluruh karyawan dan agen bertanggung jawab menjaga keamanan data nasabah yang mereka akses."),
				heading(2, "Sanksi"),
				paraText("Pelanggaran terhadap kebijakan ini dikenakan sanksi sesuai peraturan kepegawaian hingga proses hukum."),
			),
		},

		// ---- Author the remaining 10 below in the same style ----
		// sop:       Akuisisi Nasabah Baru (maya.putri, approved, mermaid sales funnel "demo-sales-funnel")
		// sop:       Follow-up Prospek (eko.prasetyo, pending_approval)
		// sop:       Underwriting Polis (fajar.nugroho, draft)
		// kebijakan: Anti-Fraud Klaim (rina.kusuma, in_review)
		// kebijakan: Komisi Agen (maya.putri, draft)
		// kebijakan: Retensi Dokumen Polis (fajar.nugroho, draft)
		// juknis:    Pengisian Form SPAJ (eko.prasetyo, approved)
		// juknis:    Verifikasi Dokumen Klaim (rina.kusuma, pending_approval)
		// juknis:    Penggunaan Aplikasi Agen (maya.putri, draft)
		// juknis:    Perhitungan Premi (lina.marlina, draft, mermaid "demo-premium-calc" + a table() rate table)
	}
}
```

- [ ] **Step 2: Author the remaining ten documents** following the comment markers above, using genuine insurance prose and the section structure for each type. For Perhitungan Premi include e.g.:

```go
table(
	tableRow(tableHeaderCell("Kelas Risiko"), tableHeaderCell("Tarif Dasar / Tahun"), tableHeaderCell("Faktor Usia")),
	tableRow(tableCell("Rendah"), tableCell("Rp 1.200.000"), tableCell("1,0")),
	tableRow(tableCell("Sedang"), tableCell("Rp 1.800.000"), tableCell("1,3")),
	tableRow(tableCell("Tinggi"), tableCell("Rp 2.500.000"), tableCell("1,6")),
),
```

- [ ] **Step 3: Commit**

```bash
git add cmd/seed-demo/content.go
git commit -m "feat(seed-demo): 12 insurance document bodies"
```

---

### Task 3: Identity seeding (`identity.go`)

**Files:**
- Create: `cmd/seed-demo/identity.go`

Reuses the `cmd/seed-e2e/main.go` patterns: `ensureUser` (partner + user + optional superadmin group), `ensureWorkspace`, `ensureMember`, `ensureRole`. Adds team creation + team membership.

- [ ] **Step 1: Write the roster + seeding functions**

```go
package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/modules/core/group"
	"dms-2/internal/modules/core/partner"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/crypto"
)

const demoPassword = "demo12345"

const (
	wsName = "Asuransi Nusantara"
	wsSlug = "asuransi"
)

func roster() []demoUser {
	return []demoUser{
		{"budi.santoso", "Budi Santoso", "budi.santoso@asuransi.local", "male", "Jakarta", "admin_sp3", "Underwriting", true},
		{"siti.rahmawati", "Siti Rahmawati", "siti.rahmawati@asuransi.local", "female", "Bandung", "approver", "Klaim", false},
		{"agus.wijaya", "Agus Wijaya", "agus.wijaya@asuransi.local", "male", "Surabaya", "approver", "Underwriting", false},
		{"dewi.lestari", "Dewi Lestari", "dewi.lestari@asuransi.local", "female", "Jakarta", "reviewer", "Pemasaran", false},
		{"rudi.hartono", "Rudi Hartono", "rudi.hartono@asuransi.local", "male", "Semarang", "reviewer", "Klaim", false},
		{"maya.putri", "Maya Putri", "maya.putri@asuransi.local", "female", "Jakarta", "drafter", "Pemasaran", false},
		{"fajar.nugroho", "Fajar Nugroho", "fajar.nugroho@asuransi.local", "male", "Yogyakarta", "drafter", "Underwriting", false},
		{"rina.kusuma", "Rina Kusuma", "rina.kusuma@asuransi.local", "female", "Medan", "drafter", "Klaim", false},
		{"eko.prasetyo", "Eko Prasetyo", "eko.prasetyo@asuransi.local", "male", "Bekasi", "drafter", "Pemasaran", false},
		{"lina.marlina", "Lina Marlina", "lina.marlina@asuransi.local", "female", "Depok", "drafter", "Underwriting", false},
	}
}

func teams() []string { return []string{"Pemasaran", "Underwriting", "Klaim"} }

// seedIdentity creates all users, the workspace, teams, memberships, and role
// assignments. Idempotent. Returns the workspace ID + username->id map.
func seedIdentity(ctx context.Context, pool *pgxpool.Pool) (*seeded, error) {
	userRepo := user.NewRepository(pool)
	partnerRepo := partner.NewRepository(pool)
	groupRepo := group.NewRepository(pool)

	ids := map[string]int64{}
	for _, u := range roster() {
		id, err := ensureUser(ctx, pool, userRepo, partnerRepo, groupRepo, u)
		if err != nil {
			return nil, fmt.Errorf("user %s: %w", u.Username, err)
		}
		ids[u.Username] = id
	}

	adminID := ids["budi.santoso"]
	wsID, err := ensureWorkspace(ctx, pool, adminID)
	if err != nil {
		return nil, fmt.Errorf("workspace: %w", err)
	}

	teamIDs := map[string]int64{}
	for _, t := range teams() {
		tid, err := ensureTeam(ctx, pool, wsID, t, adminID)
		if err != nil {
			return nil, fmt.Errorf("team %s: %w", t, err)
		}
		teamIDs[t] = tid
	}

	for _, u := range roster() {
		uid := ids[u.Username]
		if err := ensureMember(ctx, pool, wsID, uid); err != nil {
			return nil, fmt.Errorf("member %s: %w", u.Username, err)
		}
		if err := ensureRole(ctx, pool, wsID, uid, u.Role); err != nil {
			return nil, fmt.Errorf("role %s: %w", u.Username, err)
		}
		if err := ensureTeamMember(ctx, pool, teamIDs[u.Team], uid); err != nil {
			return nil, fmt.Errorf("team-member %s: %w", u.Username, err)
		}
	}

	return &seeded{WorkspaceID: wsID, UserIDs: ids}, nil
}

func ensureUser(ctx context.Context, pool *pgxpool.Pool, userRepo *user.Repository,
	partnerRepo *partner.Repository, groupRepo *group.Repository, u demoUser) (int64, error) {
	hash, err := crypto.HashPassword(demoPassword)
	if err != nil {
		return 0, fmt.Errorf("hash: %w", err)
	}
	existing, err := userRepo.GetByUsername(ctx, u.Username)
	if err == nil && existing != nil {
		if err := userRepo.UpdatePasswordHash(ctx, existing.ID, hash, false); err != nil {
			return 0, fmt.Errorf("refresh pwd: %w", err)
		}
		if _, err := pool.Exec(ctx,
			`UPDATE core_user SET failed_attempts=0, locked_until=NULL, active=TRUE WHERE id=$1`,
			existing.ID); err != nil {
			return 0, fmt.Errorf("unlock: %w", err)
		}
		return existing.ID, nil
	}
	if err != nil && !errors.Is(err, user.ErrNotFound) {
		return 0, fmt.Errorf("lookup: %w", err)
	}
	email := u.Email
	p, err := partnerRepo.Create(ctx, partner.CreateInput{Kind: partner.KindPerson, Name: u.Name, Email: &email})
	if err != nil {
		return 0, fmt.Errorf("partner: %w", err)
	}
	created, err := userRepo.Create(ctx, p.ID, u.Username, hash)
	if err != nil {
		return 0, fmt.Errorf("user: %w", err)
	}
	if err := userRepo.UpdatePasswordHash(ctx, created.ID, hash, false); err != nil {
		return 0, fmt.Errorf("clear must_change: %w", err)
	}
	if u.Superadmin {
		super, err := groupRepo.GetByCode(ctx, "core.superadmin")
		if err != nil {
			return 0, fmt.Errorf("get superadmin: %w", err)
		}
		if err := groupRepo.AssignUser(ctx, created.ID, super.ID, created.ID); err != nil {
			return 0, fmt.Errorf("assign superadmin: %w", err)
		}
	}
	return created.ID, nil
}

func ensureWorkspace(ctx context.Context, pool *pgxpool.Pool, createdBy int64) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO sp3_workspace (name, slug, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, wsName, wsSlug, createdBy).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("workspace upsert: %w", err)
	}
	return id, nil
}

func ensureTeam(ctx context.Context, pool *pgxpool.Pool, wsID int64, name string, createdBy int64) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO sp3_team (workspace_id, name, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (workspace_id, name) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, wsID, name, createdBy).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("team upsert: %w", err)
	}
	return id, nil
}

func ensureMember(ctx context.Context, pool *pgxpool.Pool, wsID, userID int64) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_member (workspace_id, user_id)
		VALUES ($1, $2) ON CONFLICT DO NOTHING`, wsID, userID)
	return err
}

func ensureTeamMember(ctx context.Context, pool *pgxpool.Pool, teamID, userID int64) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_team_member (team_id, user_id)
		VALUES ($1, $2) ON CONFLICT DO NOTHING`, teamID, userID)
	return err
}

func ensureRole(ctx context.Context, pool *pgxpool.Pool, wsID, userID int64, role string) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_role_assignment (workspace_id, principal_type, principal_id, role)
		VALUES ($1, 'user', $2, $3) ON CONFLICT DO NOTHING`, wsID, userID, role)
	return err
}
```

- [ ] **Step 2: Commit**

```bash
git add cmd/seed-demo/identity.go
git commit -m "feat(seed-demo): users, workspace, teams, members, roles"
```

---

### Task 4: Document seeding via service layer (`documents.go`)

**Files:**
- Create: `cmd/seed-demo/documents.go`

- [ ] **Step 1: Write the document seeding logic**

```go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/document"
)

// transition chain edges in order; each edge names the role-holding actor
// username used to drive it. admin_sp3 (budi) also satisfies all edges, but we
// use distinct actors for a natural multi-actor audit trail.
type edge struct {
	to    string
	actor string // username
}

func chainTo(target string) []edge {
	all := []edge{
		{"in_review", "CREATOR"}, // CREATOR replaced with the doc's drafter
		{"pending_approval", "dewi.lestari"},
		{"approved", "siti.rahmawati"},
	}
	switch target {
	case "draft":
		return nil
	case "in_review":
		return all[:1]
	case "pending_approval":
		return all[:2]
	case "approved":
		return all
	default:
		return nil
	}
}

func seedDocuments(ctx context.Context, pool *pgxpool.Pool, svc *document.Service,
	search *document.SearchSync, codec *document.HTTPYjsCodec, s *seeded) error {
	for _, d := range demoDocs() {
		creatorID, ok := s.UserIDs[d.Creator]
		if !ok {
			return fmt.Errorf("unknown creator %q", d.Creator)
		}

		// 1. Create via service (emits doc.create audit; actor = creator).
		createCtx := auth.WithUser(ctx, creatorID)
		doc, err := svc.Create(createCtx, s.WorkspaceID, creatorID,
			document.CreateInput{Title: d.Title, Type: d.Type})
		if err != nil {
			return fmt.Errorf("create %q: %w", d.Title, err)
		}

		// 2. Stamp authorship (repo.Create leaves created_by/updated_by NULL).
		if _, err := pool.Exec(ctx,
			`UPDATE sp3_document SET created_by=$1, updated_by=$1 WHERE id=$2`,
			creatorID, doc.ID); err != nil {
			return fmt.Errorf("stamp author %q: %w", d.Title, err)
		}

		// 3. Seed body into Yjs (skips if doc already has updates).
		if err := seedBody(ctx, pool, codec, doc.ID, creatorID, d.Body); err != nil {
			return fmt.Errorf("seed body %q: %w", d.Title, err)
		}

		// 4. Sync FTS so global search finds it.
		if err := search.SyncFromBodyJSON(ctx, doc.ID, d.Body); err != nil {
			return fmt.Errorf("fts %q: %w", d.Title, err)
		}

		// 5. Drive workflow transitions for non-draft targets.
		for _, e := range chainTo(d.TargetStatus) {
			actor := e.actor
			if actor == "CREATOR" {
				actor = d.Creator
			}
			actorID, ok := s.UserIDs[actor]
			if !ok {
				return fmt.Errorf("unknown actor %q", actor)
			}
			tctx := auth.WithUser(ctx, actorID)
			note := transitionNote(e.to)
			if _, err := svc.TransitionDoc(tctx, s.WorkspaceID, doc.ID, actorID, e.to, note); err != nil {
				return fmt.Errorf("transition %q -> %s: %w", d.Title, e.to, err)
			}
		}

		slog.Info("seed-demo: document", "title", d.Title, "id", doc.ID, "status", d.TargetStatus)
	}
	return nil
}

func transitionNote(to string) string {
	switch to {
	case "in_review":
		return "Diajukan untuk direview."
	case "pending_approval":
		return "Review selesai, diteruskan untuk persetujuan."
	case "approved":
		return "Disetujui dan diterbitkan."
	default:
		return ""
	}
}

// seedBody mirrors module.go's importDocAdapter.UpdateBodyJSON: build a Yjs
// update from TipTap JSON via the sidecar, then insert it as the doc's first
// oplog entry. No-op if the doc already has updates (idempotent re-runs).
func seedBody(ctx context.Context, pool *pgxpool.Pool, codec *document.HTTPYjsCodec,
	docID, userID int64, body json.RawMessage) error {
	if len(body) == 0 {
		return nil
	}
	var existing int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM sp3_document_yjs_update WHERE document_id=$1`,
		docID).Scan(&existing); err != nil {
		return fmt.Errorf("check updates: %w", err)
	}
	if existing > 0 {
		return nil
	}
	update, err := codec.Seed(ctx, body)
	if err != nil {
		return fmt.Errorf("sidecar seed: %w", err)
	}
	if len(update) == 0 {
		return nil
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO sp3_document_yjs_update (document_id, user_id, update_data, byte_len)
		 VALUES ($1, $2, $3, $4)`, docID, userID, update, len(update)); err != nil {
		return fmt.Errorf("insert yjs: %w", err)
	}
	return nil
}
```

Note: the body is seeded as the doc's first oplog entry *before* transitions, so `TransitionDoc`'s `Materialize` captures the real content into the approved snapshot. The FTS sync runs from the authored JSON directly (not affected by transitions).

- [ ] **Step 2: Commit**

```bash
git add cmd/seed-demo/documents.go
git commit -m "feat(seed-demo): create + body-seed + workflow-drive documents"
```

---

### Task 5: Entrypoint + wiring (`main.go`)

**Files:**
- Create: `cmd/seed-demo/main.go`

- [ ] **Step 1: Write main.go**

```go
// Package main seeds realistic insurance-industry demo data for client
// presentations: 10 users, an "Asuransi Nusantara" workspace with 3 teams,
// and 12 documents (3 types x 4) with TipTap bodies, Mermaid diagrams, and a
// natural workflow/audit trail. Idempotent. REQUIRES the Hocuspocus sidecar
// to be running (body seeding + workflow materialization call it).
package main

import (
	"context"
	"fmt"
	"os"

	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/config"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/log"
)

// wsNoopAudit satisfies workspace.AuditLogger. Workspace rows are created via
// direct SQL in identity.go, so this logger is never actually invoked; it
// exists only to construct workspace.Service as the document RoleResolver.
type wsNoopAudit struct{}

func (wsNoopAudit) Log(_ context.Context, _ workspace.AuditEntry) {}

// docAudit relays document service audit events to the real audit.Service so
// the demo has an authentic audit trail.
type docAudit struct{ svc *audit.Service }

func (a docAudit) Log(ctx context.Context, e document.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, DocumentID: e.DocumentID,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID,
		Metadata: e.Metadata, Success: e.Success, ErrorMessage: e.ErrorMessage,
	})
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	logger := log.New(cfg.Env)
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("db connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Wire the real document service (notifier=nil → no SMTP fan-out).
	auditSvc := audit.NewService(audit.NewRepository(pool), email.NewDBResolver(pool))
	wsSvc := workspace.NewService(workspace.NewRepository(pool), wsNoopAudit{})
	docRepo := document.NewRepository(pool)
	codec := document.NewHTTPYjsCodec()
	docSvc := document.NewService(docRepo, wsSvc, codec, nil, docAudit{svc: auditSvc})
	search := document.NewSearchSync(pool)
	docSvc.SetSearchSync(search)

	s, err := seedIdentity(ctx, pool)
	if err != nil {
		logger.Error("seed identity", "err", err)
		os.Exit(1)
	}
	logger.Info("seed-demo: identity done", "workspace_id", s.WorkspaceID, "users", len(s.UserIDs))

	if err := seedDocuments(ctx, pool, docSvc, search, codec, s); err != nil {
		logger.Error("seed documents", "err", err)
		os.Exit(1)
	}

	logger.Info("seed-demo: done",
		"login", "budi.santoso / "+demoPassword+" (superadmin)",
		"workspace_slug", wsSlug)
}
```

(`auth` is imported only by `documents.go`, not `main.go` — keep the import lists per-file accordingly.)

- [ ] **Step 2: Build the whole command**

Run: `go build ./cmd/seed-demo/`
Expected: PASS (no output). Fix any compile errors (unused imports, signature mismatches) before continuing.

- [ ] **Step 3: Vet**

Run: `go vet ./cmd/seed-demo/`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add cmd/seed-demo/main.go
git commit -m "feat(seed-demo): entrypoint + service wiring"
```

---

### Task 6: Makefile target + run/verify

**Files:**
- Modify: `Makefile`

- [ ] **Step 1: Add the target** (place near the existing `seed` / `seed-e2e` targets; match their style)

```makefile
.PHONY: seed-demo
seed-demo: ## Seed insurance demo data (requires sidecar running)
	go run ./cmd/seed-demo
```

- [ ] **Step 2: Full reset + seed dry-run against the dev DB**

Run, in order:
```bash
docker compose down
docker compose up -d postgres
make migrate
make seed
# start the Hocuspocus sidecar in another terminal (must expose /internal/seed + /internal/materialize)
make seed-demo
```
Expected: `seed-demo: done` log line with the budi.santoso login. No error exit.

- [ ] **Step 3: Verify idempotency**

Run: `make seed-demo` again.
Expected: completes without error; no duplicate documents (still 12), no duplicate snapshots/audit (body + transitions skipped because oplog/status already present).

Run to confirm counts:
```bash
docker compose exec -T postgres psql -U postgres -d dms2 -c "SELECT type, status, count(*) FROM sp3_document GROUP BY 1,2 ORDER BY 1,2;"
```
Expected: 12 rows total across types; per type 1 approved, 1 in pipeline (in_review/pending_approval), 2 draft. Approved rows have a non-null `document_number`.

- [ ] **Step 4: UI verification**

Start the app, log in as `budi.santoso` / `demo12345`:
- Workspace "Asuransi Nusantara" lists 12 documents.
- Open "Proses Klaim Asuransi" → Mermaid claim-flow diagram renders.
- Open an approved doc (e.g., "Perlindungan Data Nasabah") → has a document number + snapshot/version history.
- Open the audit log surface → shows `doc.create` + `workflow.transition` entries with the expected actors (drafter created; dewi.lestari / siti.rahmawati transitioned).
- Global search for a phrase from a body (e.g., "investigasi") → returns the matching document.

- [ ] **Step 5: Commit**

```bash
git add Makefile
git commit -m "feat(seed-demo): make seed-demo target"
```

---

## Self-Review

**Spec coverage:**
- Reset & run order → Task 6 Step 2. ✅
- 10 person users, names = user, password demo12345, 1 superadmin → Task 3 roster + ensureUser. ✅
- Workspace "Asuransi Nusantara", dept_code NULL, 3 teams, members, role distribution → Task 3. ✅
- 12 documents (3×4), insurance-themed, TipTap structure per type → Tasks 1–2. ✅
- Mermaid in 3 docs → Task 1 sources + Task 2 placement. ✅
- Status mix 1 approved / 1 pending / 2 draft per type, driven naturally → Task 4 `chainTo` + roster. ✅
- Authentic audit + numbering via service layer → Task 4 (Create + TransitionDoc with `auth.WithUser` actors); numbering auto-allocated inside TransitionDoc on first `approved`. ✅
- FTS / global search → Task 4 `SyncFromBodyJSON`. ✅
- Idempotency → upserts + oplog/status guards (Task 3, Task 4, Task 6 Step 3). ✅
- created_by stamped (repo.Create leaves it NULL) → Task 4 Step 1. ✅

**Placeholder scan:** The only intentional authoring gap is Task 2 Step 2 (write the remaining 10 document bodies) — this is content authoring with a fully-specified builder API + two worked examples + per-type structure, not a logic placeholder. Everything else is complete code.

**Type consistency:** `demoUser`, `demoDoc`, `seeded`, `node`, builder names (`heading`, `para`, `bulletList`, `orderedList`, `table`, `mermaid`, `doc`), and service signatures (`document.NewService(repo, roles, codec, notifier, audit)`, `Create(ctx, wsID, uid, CreateInput{Title,Type})`, `TransitionDoc(ctx, wsID, docID, actorID, to, note)`, `SyncFromBodyJSON(ctx, docID, body)`, `codec.Seed(ctx, body)`) match the real code verified in `service.go`, `repository.go`, `searchsync.go`, `yjs_codec.go`, and `module.go`.
