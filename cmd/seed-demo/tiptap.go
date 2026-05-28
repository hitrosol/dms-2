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

// mermaid builds a Mermaid diagram block. diagramId is deterministic so re-seeds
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
