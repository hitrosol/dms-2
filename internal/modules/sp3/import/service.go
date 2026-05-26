package sp3import

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// DocCreator is the narrow contract for creating a sp3_document. Lives in
// the document package; adapter wires it in module.go.
type DocCreator interface {
	Create(ctx context.Context, workspaceID, userID int64, title, docType string) (docID int64, err error)
}

// RoleChecker gates upload (drafter+ only).
type RoleChecker interface {
	HasAnyRole(ctx context.Context, workspaceID, userID int64, roles []string) (bool, error)
}

type Service struct {
	repo       *Repository
	docs       DocCreator
	auth       RoleChecker
	audit      ImportLogger
	storageDir string
	maxBytes   int64
}

func NewService(repo *Repository, docs DocCreator, auth RoleChecker, audit ImportLogger, storageDir string, maxMB int) *Service {
	if maxMB <= 0 {
		maxMB = 50
	}
	return &Service{
		repo: repo, docs: docs, auth: auth, audit: audit,
		storageDir: storageDir, maxBytes: int64(maxMB) * 1024 * 1024,
	}
}

// CreateImportInput is one entry of the upload batch.
type CreateImportInput struct {
	WorkspaceID          int64
	UserID               int64
	Title                string
	Type                 string // "kebijakan" | "sop" | "juknis"
	RequestedFinalStatus string // "draft" | "approved"
	Filename             string
	Content              []byte // raw PDF bytes
}

// CreateImport validates input, gate-checks role, creates the document,
// writes the PDF to disk, and inserts the import row (status='pending').
func (s *Service) CreateImport(ctx context.Context, in CreateImportInput) (*Row, error) {
	if err := validateInput(in, s.maxBytes); err != nil {
		return nil, err
	}

	ok, err := s.auth.HasAnyRole(ctx, in.WorkspaceID, in.UserID,
		[]string{"drafter", "reviewer", "approver", "admin_sp3"})
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrForbidden
	}

	docID, err := s.docs.Create(ctx, in.WorkspaceID, in.UserID, in.Title, in.Type)
	if err != nil {
		return nil, fmt.Errorf("create doc: %w", err)
	}

	pdfPath := filepath.Join(s.storageDir, strconv.FormatInt(docID, 10)+".pdf")
	if err := writeAtomic(pdfPath, in.Content); err != nil {
		return nil, fmt.Errorf("write pdf: %w", err)
	}

	row, err := s.repo.Insert(ctx, CreateRowInput{
		DocumentID:           docID,
		PDFPath:              pdfPath,
		PDFSizeBytes:         int64(len(in.Content)),
		UploadedBy:           in.UserID,
		RequestedFinalStatus: in.RequestedFinalStatus,
	})
	if err != nil {
		os.Remove(pdfPath)
		return nil, err
	}

	if s.audit != nil {
		s.audit.Log(ctx, "import.create", docID, map[string]any{
			"filename":     in.Filename,
			"size_bytes":   int64(len(in.Content)),
			"workspace_id": in.WorkspaceID,
		})
	}
	return row, nil
}

// Retry re-queues a failed (or completed) import. drafter+ check.
func (s *Service) Retry(ctx context.Context, workspaceID, userID, docID int64) error {
	ok, err := s.auth.HasAnyRole(ctx, workspaceID, userID,
		[]string{"drafter", "reviewer", "approver", "admin_sp3"})
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	row, err := s.repo.Get(ctx, docID)
	if err != nil {
		return err
	}
	if err := s.repo.Requeue(ctx, docID); err != nil {
		return err
	}
	if s.audit != nil {
		s.audit.Log(ctx, "import.retry", docID, map[string]any{
			"old_status": string(row.OCRStatus),
		})
	}
	return nil
}

// ServeFile returns the raw PDF bytes for download.
func (s *Service) ServeFile(ctx context.Context, docID int64) ([]byte, error) {
	row, err := s.repo.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(row.PDFPath)
}

// Repo exposes the repository for handler list/get paths.
func (s *Service) Repo() *Repository { return s.repo }

func validateInput(in CreateImportInput, maxBytes int64) error {
	if in.WorkspaceID == 0 {
		return fmt.Errorf("%w: workspace_id required", ErrInvalidInput)
	}
	if in.UserID == 0 {
		return fmt.Errorf("%w: user_id required", ErrInvalidInput)
	}
	switch in.Type {
	case "kebijakan", "sop", "juknis":
	default:
		return fmt.Errorf("%w: type must be kebijakan|sop|juknis", ErrInvalidInput)
	}
	switch in.RequestedFinalStatus {
	case "draft", "approved":
	default:
		return fmt.Errorf("%w: requested_final_status must be draft|approved", ErrInvalidInput)
	}
	if len(in.Title) == 0 || len(in.Title) > 500 {
		return fmt.Errorf("%w: title length", ErrInvalidInput)
	}
	if int64(len(in.Content)) > maxBytes {
		return fmt.Errorf("%w (max %d bytes)", ErrFileTooLarge, maxBytes)
	}
	if !looksLikePDF(in.Content) {
		return ErrNotPDF
	}
	return nil
}

func looksLikePDF(b []byte) bool {
	return len(b) >= 5 && bytes.HasPrefix(b, []byte("%PDF-"))
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".import-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		tmp.Close()
		os.Remove(tmp.Name())
	}()
	if _, err := io.Copy(tmp, bytes.NewReader(data)); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
