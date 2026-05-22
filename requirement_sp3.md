# Requirement SP3 — Sistem Pengelolaan Panduan Perusahaan

> **Sumber:** Email RFI dari calon customer
> **Tanggal diterima:** 2026-05-22
> **Target demo:** Jumat, 2026-05-29
> **Branch:** `SP3`

---

## 1. Ruang Lingkup (dari email client)

Sistem Pengelolaan Dokumen Perusahaan yang mencakup:

- **Kebijakan**
- **SOP** (Standard Operating Procedure)
- **Juknis** (Petunjuk Teknis)

## 2. Daftar Requirement Resmi (verbatim dari client)

| # | Requirement | Catatan Awal |
|---|---|---|
| R1 | System dapat mengakomodir pengelolaan dokumen perusahaan | CRUD + lifecycle dokumen (draft → review → approved → archived) |
| R2 | Memberikan notifikasi masa jatuh tempo melalui email dan media lainnya kepada PIC terkait | Butuh: field tanggal jatuh tempo, PIC per-dokumen, email service, channel lain (WA? in-app?) |
| R3 | Memiliki audit trail | Sudah ada di core (4-column audit: created/updated by/at). Mungkin perlu detail per-field change |
| R4 | Dapat membaca scan dan dapat dicari melalui engine tools "search" | OCR untuk scan PDF/image + full-text search engine |
| R5 | Memberikan laporan dashboard pengelolaan dan disajikan untuk menjadi laporan kepada manajemen | Dashboard: jumlah dokumen per status, jatuh tempo dekat, aktivitas user, dll |
| R6 | Dapat dilakukan perubahan hanya beberapa bagian saja dari total keseluruhan dokumen dan tercatat dalam log dokumen | Versioning per-section (bukan per-file). Setiap perubahan tercatat |
| R7 | Generate penomoran | Auto-numbering dokumen, kemungkinan dengan pola (mis. `SOP/HRD/2026/001`) |

## 3. Tambahan & Klarifikasi dari User (2026-05-22)

### 3.1 Editor & Stack

- **Format dokumen**: diketik langsung di sistem (bukan upload Word/PDF)
- **Library editor**: [**Docmost**](https://docmost.com/) — Notion-like open-source editor
- **Pendekatan**: integrate Docmost sebagai editor engine, **bangun layer kustom di atasnya** untuk workflow, numbering, visibility, dan analytics

### 3.2 Fitur Tambahan (di luar email RFI)

| # | Fitur | Catatan |
|---|---|---|
| F1 | **Multi-editing (collaborative)** | Beberapa user bisa edit dokumen bersamaan secara real-time (built-in di Docmost via Y.js). Selling point penting buat client. |
| F2 | **Inline comment** | Comment di kata/bagian tertentu dokumen, bukan cuma di level dokumen (built-in di Docmost). |
| F3 | **Workflow approval bertingkat** | Drafter (tulis) → Reviewer (review tim) → Approver (final). Hanya setelah approved baru dokumen "terbit". |
| F4 | **Visibility berbasis status** | ⚠️ Krusial: **user biasa HANYA bisa melihat versi yang sudah di-approve**. Selama dokumen di-revisi (belum approved), user biasa **tidak bisa melihat sama sekali** — termasuk tidak bisa melihat log perubahan. |
| F5 | **Acknowledgement / "sudah dibaca"** | User biasa bisa menandai bahwa mereka sudah membaca dokumen. Tersimpan per-user per-dokumen-version. |
| F6 | **Analitik bacaan dokumen** | Laporan: dokumen mana yang paling banyak dibaca, di-acknowledge oleh departemen mana, tren waktu, dll. |
| F7 | **Audit log per-perubahan (granular)** | Setiap perubahan tercatat (siapa, kapan, perubahan apa) — terkait R6 dari email client, tapi diperluas: log harus detail sampai level perubahan kata/section. |
| F8 | **Auto-numbering dokumen** | Penomoran otomatis dengan pola (mis. `SOP/HRD/2026/001`) — sama dengan R7. |

## 4. Pertanyaan / Asumsi yang Perlu Dikonfirmasi

Status: ✅ = terjawab, ❓ = belum

| # | Pertanyaan | Status | Jawaban |
|---|---|---|---|
| Q1 | Format dokumen utama? | ✅ | Diketik langsung pakai **Docmost** (Notion-like editor) |
| Q2 | Versioning per-section atau diff teks bebas? | ❓ | Docmost natively versioning page-level; perlu evaluasi: cukup, atau perlu ekstensi per-block? |
| Q3 | OCR engine — lokal atau cloud? | ❓ | (kalau dokumen diketik langsung, OCR mungkin hanya untuk attachment scan referensi — perlu konfirmasi) |
| Q4 | Search engine — Postgres FTS atau dedicated? | ❓ | Docmost punya search built-in (perlu cek engine-nya); mungkin cukup untuk demo |
| Q5 | Channel notifikasi selain email? | ❓ | Sebut "media lainnya" — in-app? WhatsApp? Perlu konfirmasi prioritas. |
| Q6 | Pola penomoran — standar customer atau kita usulkan? | ❓ | Usulkan default `<TYPE>/<DEPT>/<YYYY>/<NNN>`, customer bisa override |
| Q7 | Role / approver — siapa saja? | ✅ | **Drafter** (tulis) → **Reviewer** (review tim) → **Approver** (final). Plus **User biasa** (read-only, hanya approved version) |
| Q8 | Retention / arsip dokumen lama? | ❓ | Perlu konfirmasi (umumnya kebijakan/SOP harus disimpan permanen untuk audit) |
| Q9 | **Lisensi Docmost (AGPL)**: client OK self-host? | ❓ | Docmost lisensi AGPL — kalau di-deploy ke client (self-hosted) aman, tapi kalau jadi SaaS multi-tenant perlu cek lebih dalam |

## 5. Scope Minimum untuk Demo Jumat

> Akan diisi setelah requirement final dari user.

Tujuan demo: tunjukkan **alur end-to-end** yang meyakinkan, bukan semua fitur lengkap. Prioritaskan yang **paling kelihatan** dan **paling membedakan** dari sistem document management generik.

---

## 6. Mapping Stack: Core DMS-2 + Docmost + Custom Layer

### 6.1 Dari Core Phase 1 v2 (pakai langsung)

- ✅ **Partner** umbrella → entitas "Departemen / Unit Kerja" pemilik dokumen, atau "Pegawai" sebagai PIC
- ✅ **Role Registry** → role: Drafter, Reviewer, Approver, Admin SP3, User Biasa
- ✅ **4-column audit** → audit dasar tingkat tabel

### 6.2 Dari Docmost (pakai built-in)

- ✅ Rich text editor (block-based, Notion-like)
- ✅ Collaborative editing real-time (F1)
- ✅ Inline comment per kata/section (F2)
- ✅ Page versioning native
- ✅ Search built-in
- ✅ Page tree / hierarchy

### 6.3 Custom Layer yang Harus Dibangun (di branch SP3)

| # | Komponen | Terkait |
|---|---|---|
| C1 | Entity **Document** (wrapper di atas Docmost page) dengan field: type (Kebijakan/SOP/Juknis), nomor, departemen, PIC, status, tanggal terbit, jatuh tempo | R1, R7 |
| C2 | **Workflow engine** (Draft → In Review → Approved → Archived) | F3 |
| C3 | **Visibility filter**: user biasa hanya lihat versi approved; saat revisi, dokumen "hilang" untuk user biasa sampai approval baru | F4 ⚠️ critical |
| C4 | **Auto-numbering** generator dengan pola customizable | R7, F8 |
| C5 | **Granular audit log** per-perubahan (siapa edit apa, kapan) — di atas history Docmost | R3, F7 |
| C6 | **Acknowledgement table**: (user_id, document_id, version, ack_at) | F5 |
| C7 | **Analytics**: view count, ack count, breakdown by departemen | F6, R5 |
| C8 | **Notification service**: due-date reminder via email (+ channel lain TBD) | R2 |
| C9 | **Dashboard** management: status dokumen, jatuh tempo dekat, ack rate, dll | R5 |
| C10 | **OCR pipeline** (kalau masih relevan untuk attachment scan) | R4 — perlu konfirmasi |

### 6.4 Catatan Integrasi

- Docmost punya backend sendiri (NestJS + Postgres). Opsi integrasi:
  - **Opsi A**: deploy Docmost terpisah, sistem DMS-2 (Go) komunikasi via API & SSO
  - **Opsi B**: pakai Postgres bersama, DMS-2 baca/write ke tabel Docmost langsung untuk metadata, edit konten via Docmost UI yang di-embed
  - **Opsi C**: fork Docmost dan modifikasi (paling fleksibel tapi paling berat)
- Untuk demo Jumat, **Opsi A** paling cepat — embed Docmost via iframe/subdomain, DMS-2 handle workflow di luar.
