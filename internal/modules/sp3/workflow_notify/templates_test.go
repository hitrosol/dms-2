package workflow_notify

import (
	"strings"
	"testing"
)

func sampleData() TemplateData {
	return TemplateData{
		DocTitle:    "Kebijakan Pengadaan",
		DocID:       42,
		WorkspaceID: 7,
		Actor:       "andi",
		Note:        "Tolong cek angka di bagian 3",
		AppBaseURL:  "https://dms.example.com",
	}
}

func TestRender_DraftToInReview(t *testing.T) {
	sub, body, ok := Render("draft", "in_review", sampleData())
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if !strings.Contains(sub, "Kebijakan Pengadaan") {
		t.Errorf("subject missing doc title: %q", sub)
	}
	for _, want := range []string{"andi", "Kebijakan Pengadaan", "Tolong cek angka", "https://dms.example.com/sp3/workspaces/7/doc/42"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q\nbody=%s", want, body)
		}
	}
}

func TestRender_PendingApprovalToApproved(t *testing.T) {
	sub, body, ok := Render("pending_approval", "approved", sampleData())
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if !strings.Contains(sub, "Kebijakan Pengadaan") {
		t.Errorf("subject missing doc title: %q", sub)
	}
	if !strings.Contains(body, "disetujui") {
		t.Errorf("body should mention approval: %s", body)
	}
}

func TestRender_RejectVariants(t *testing.T) {
	_, body, ok := Render("in_review", "draft", sampleData())
	if !ok {
		t.Fatalf("in_review->draft template missing")
	}
	if !strings.Contains(body, "dikembalikan") && !strings.Contains(body, "Kembalikan") {
		t.Errorf("reject body should mention return-to: %s", body)
	}

	_, _, ok = Render("pending_approval", "in_review", sampleData())
	if !ok {
		t.Fatalf("pending_approval->in_review template missing")
	}
}

func TestRender_InReviewToPendingApproval(t *testing.T) {
	_, body, ok := Render("in_review", "pending_approval", sampleData())
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if !strings.Contains(body, "approval") && !strings.Contains(body, "Approval") {
		t.Errorf("body should mention approval step: %s", body)
	}
}

func TestRender_EmptyNote(t *testing.T) {
	data := sampleData()
	data.Note = ""
	_, body, ok := Render("draft", "in_review", data)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if strings.Contains(body, "Catatan:") {
		t.Errorf("empty note should NOT produce Catatan: line, body=%s", body)
	}
}

func TestRender_UnknownTransition(t *testing.T) {
	_, _, ok := Render("draft", "archived", sampleData())
	if ok {
		t.Fatalf("expected ok=false for unmapped transition")
	}
}
