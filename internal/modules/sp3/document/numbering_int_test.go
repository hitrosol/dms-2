//go:build integration

package document_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/sp3/document"
)

// On first transition to 'approved' the document gets a rendered
// document_number from the workspace's pattern. The workspace fixture has
// the default pattern '{TYPE}/{DEPT}/{YYYY}/{NNN}' with no dept_code, so
// the {DEPT} segment collapses out cleanly.
func TestService_TransitionDoc_AssignsDocumentNumberOnApprove(t *testing.T) {
	f := setupWorkflowTest(t)

	docID := mustCreateDoc(t, f, f.drafterUID, "First SOP")

	// Verify pre-approval number is NULL.
	doc, err := f.svc.Get(f.ctx, docID, f.drafterUID)
	require.NoError(t, err)
	require.Nil(t, doc.DocumentNumber)

	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.drafterUID, "in_review", "")
	require.NoError(t, err)
	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.reviewerUID, "pending_approval", "")
	require.NoError(t, err)
	res, err := f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.approverUID, "approved", "")
	require.NoError(t, err)

	require.NotNil(t, res.Document.DocumentNumber, "document_number should be assigned on Approve")
	year := time.Now().Year()
	require.Equal(t, fmt.Sprintf("SOP/%d/001", year), *res.Document.DocumentNumber)
}

// Second SOP approved in the same year gets the next sequence number, and
// counter values are per-(workspace, type, year) — a kebijakan starts its
// own sequence independent of SOP.
func TestService_TransitionDoc_CounterPerTypePerYear(t *testing.T) {
	f := setupWorkflowTest(t)
	year := time.Now().Year()

	// Two SOPs.
	for i, want := range []string{
		fmt.Sprintf("SOP/%d/001", year),
		fmt.Sprintf("SOP/%d/002", year),
	} {
		docID := mustCreateDoc(t, f, f.drafterUID, fmt.Sprintf("SOP %d", i))
		approveDoc(t, f, docID)
		doc, err := f.svc.Get(f.ctx, docID, f.drafterUID)
		require.NoError(t, err)
		require.NotNil(t, doc.DocumentNumber)
		require.Equal(t, want, *doc.DocumentNumber)
	}

	// One kebijakan — independent counter starts at 001.
	kebDoc, err := f.svc.Create(f.ctx, f.wsID, f.drafterUID, document.CreateInput{
		Title: "First Kebijakan", Type: "kebijakan",
	})
	require.NoError(t, err)
	approveDoc(t, f, kebDoc.ID)
	keb, err := f.svc.Get(f.ctx, kebDoc.ID, f.drafterUID)
	require.NoError(t, err)
	require.NotNil(t, keb.DocumentNumber)
	require.Equal(t, fmt.Sprintf("KEBIJAKAN/%d/001", year), *keb.DocumentNumber)
}

// document_number is sticky — once assigned, the Revisi cycle
// (approved → draft → ... → approved) reuses the same number.
func TestService_TransitionDoc_NumberStableAcrossRevisi(t *testing.T) {
	f := setupWorkflowTest(t)
	year := time.Now().Year()

	docID := mustCreateDoc(t, f, f.drafterUID, "Sticky")
	approveDoc(t, f, docID)

	doc, err := f.svc.Get(f.ctx, docID, f.drafterUID)
	require.NoError(t, err)
	require.NotNil(t, doc.DocumentNumber)
	first := *doc.DocumentNumber
	require.Equal(t, fmt.Sprintf("SOP/%d/001", year), first)

	// Revisi cycle: approved → draft → in_review → pending_approval → approved.
	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.drafterUID, "draft", "Revisi")
	require.NoError(t, err)
	approveDoc(t, f, docID)

	doc, err = f.svc.Get(f.ctx, docID, f.drafterUID)
	require.NoError(t, err)
	require.NotNil(t, doc.DocumentNumber)
	require.Equal(t, first, *doc.DocumentNumber, "number must be sticky across Revisi cycles")
}

// Honors a custom pattern + dept_code set on the workspace.
func TestService_TransitionDoc_RendersWithCustomPatternAndDept(t *testing.T) {
	f := setupWorkflowTest(t)
	year := time.Now().Year()

	_, err := f.pool.Exec(f.ctx, `
		UPDATE sp3_workspace
		   SET numbering_pattern = '{DEPT}-{TYPE}-{YYYY}{MM}-{NNNN}',
		       dept_code = 'HRD'
		 WHERE id = $1`, f.wsID)
	require.NoError(t, err)

	docID := mustCreateDoc(t, f, f.drafterUID, "With Dept")
	approveDoc(t, f, docID)

	doc, err := f.svc.Get(f.ctx, docID, f.drafterUID)
	require.NoError(t, err)
	require.NotNil(t, doc.DocumentNumber)
	month := int(time.Now().Month())
	require.Equal(t, fmt.Sprintf("HRD-SOP-%d%02d-0001", year, month), *doc.DocumentNumber)
}
