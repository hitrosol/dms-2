// Package workflow_notify dispatches email notifications on SP3 workflow
// transitions. Templates + recipient resolution + outbox enqueue live here;
// the actual SMTP transport is provided by sp3/email (reused via interface).
package workflow_notify

import (
	"bytes"
	"fmt"
	"text/template"
)

// TransitionTemplate holds the un-rendered subject + body for one transition.
// Both are text/template strings — variables come from TemplateData.
type TransitionTemplate struct {
	Subject string
	Body    string
}

// TemplateData is the substitution dataset passed to text/template.Execute.
// Note may be empty; templates branch on {{if .Note}}.
type TemplateData struct {
	DocTitle    string
	DocID       int64
	WorkspaceID int64
	Actor       string // username of the user who triggered the transition
	Note        string // transition note, may be ""
	AppBaseURL  string // e.g. https://dms.example.com (no trailing slash)
}

// transitions are keyed "from->to". Adding a new pair here is the only step
// needed to enable email for a new transition (plus updating the recipient
// resolver in notifier.go).
var transitions = map[string]TransitionTemplate{
	"draft->in_review": {
		Subject: `[SP3] Review needed: {{.DocTitle}}`,
		Body: `Halo,

{{.Actor}} mengirim dokumen "{{.DocTitle}}" untuk direview.

Status: Draft → In Review
{{if .Note}}Catatan: {{.Note}}
{{end}}
Buka: {{.AppBaseURL}}/sp3/workspaces/{{.WorkspaceID}}/doc/{{.DocID}}

— DMS-2 SP3
`,
	},

	"in_review->pending_approval": {
		Subject: `[SP3] Approval needed: {{.DocTitle}}`,
		Body: `Halo,

{{.Actor}} menyelesaikan review dokumen "{{.DocTitle}}" — sekarang menunggu approval final.

Status: In Review → Pending Approval
{{if .Note}}Catatan: {{.Note}}
{{end}}
Buka: {{.AppBaseURL}}/sp3/workspaces/{{.WorkspaceID}}/doc/{{.DocID}}

— DMS-2 SP3
`,
	},

	"pending_approval->approved": {
		Subject: `[SP3] Disetujui: {{.DocTitle}}`,
		Body: `Halo,

Dokumen "{{.DocTitle}}" telah disetujui oleh {{.Actor}} dan sekarang resmi terbit.

Status: Pending Approval → Approved
{{if .Note}}Catatan: {{.Note}}
{{end}}
Buka: {{.AppBaseURL}}/sp3/workspaces/{{.WorkspaceID}}/doc/{{.DocID}}

— DMS-2 SP3
`,
	},

	"in_review->draft": {
		Subject: `[SP3] Dikembalikan ke draft: {{.DocTitle}}`,
		Body: `Halo,

Dokumen "{{.DocTitle}}" dikembalikan ke status Draft oleh {{.Actor}} — silakan perbaiki dan kirim ulang ke review.

Status: In Review → Draft
{{if .Note}}Catatan: {{.Note}}
{{end}}
Buka: {{.AppBaseURL}}/sp3/workspaces/{{.WorkspaceID}}/doc/{{.DocID}}

— DMS-2 SP3
`,
	},

	"pending_approval->in_review": {
		Subject: `[SP3] Dikembalikan ke review: {{.DocTitle}}`,
		Body: `Halo,

{{.Actor}} mengembalikan dokumen "{{.DocTitle}}" dari Pending Approval ke In Review — review ulang diperlukan.

Status: Pending Approval → In Review
{{if .Note}}Catatan: {{.Note}}
{{end}}
Buka: {{.AppBaseURL}}/sp3/workspaces/{{.WorkspaceID}}/doc/{{.DocID}}

— DMS-2 SP3
`,
	},
}

// Render produces (subject, body, ok) for the given (from, to) transition,
// substituting fields from data. Returns ok=false when no template exists
// for that pair — caller treats that as "no email needed" (silent skip).
func Render(from, to string, data TemplateData) (string, string, bool) {
	tpl, ok := transitions[from+"->"+to]
	if !ok {
		return "", "", false
	}
	sub, err := renderText(tpl.Subject, data)
	if err != nil {
		return "", "", false
	}
	body, err := renderText(tpl.Body, data)
	if err != nil {
		return "", "", false
	}
	return sub, body, true
}

func renderText(s string, data TemplateData) (string, error) {
	t, err := template.New("").Parse(s)
	if err != nil {
		return "", fmt.Errorf("parse template: %w", err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute template: %w", err)
	}
	return buf.String(), nil
}
