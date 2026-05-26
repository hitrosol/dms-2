package template

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type stubAuth struct{ canRead, canWrite bool; err error }

func (s stubAuth) CanRead(ctx context.Context, u, w int64) (bool, error)  { return s.canRead, s.err }
func (s stubAuth) CanWrite(ctx context.Context, u, w int64) (bool, error) { return s.canWrite, s.err }

func TestValidateBody(t *testing.T) {
	cases := []struct {
		name string
		body string
		ok   bool
	}{
		{"valid doc", `{"type":"doc","content":[]}`, true},
		{"empty", ``, false},
		{"not object", `["doc"]`, false},
		{"wrong root type", `{"type":"paragraph"}`, false},
		{"no type field", `{"content":[]}`, false},
		{"bad json", `{not json`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateBody(json.RawMessage(c.body))
			if c.ok && err != nil {
				t.Fatalf("expected ok, got %v", err)
			}
			if !c.ok && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !c.ok && err != nil && !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestValidateName(t *testing.T) {
	if err := validateName(""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty: want ErrInvalidInput, got %v", err)
	}
	if err := validateName("   "); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("whitespace: want ErrInvalidInput, got %v", err)
	}
	long := make([]byte, 201)
	for i := range long {
		long[i] = 'a'
	}
	if err := validateName(string(long)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("long: want ErrInvalidInput, got %v", err)
	}
	if err := validateName("OK"); err != nil {
		t.Fatalf("ok: %v", err)
	}
}

func TestValidateType(t *testing.T) {
	for _, ok := range []string{"kebijakan", "sop", "juknis"} {
		if err := validateType(ok); err != nil {
			t.Fatalf("%s: %v", ok, err)
		}
	}
	if err := validateType("memo"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad: want ErrInvalidInput, got %v", err)
	}
}

func TestService_List_Forbidden(t *testing.T) {
	s := NewService(nil, stubAuth{canRead: false}, nil)
	_, err := s.List(context.Background(), 1, 1, nil)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("want ErrForbidden, got %v", err)
	}
}

func TestService_Create_Forbidden(t *testing.T) {
	s := NewService(nil, stubAuth{canWrite: false}, nil)
	body := json.RawMessage(`{"type":"doc"}`)
	_, err := s.Create(context.Background(), 1, 1, CreateInput{Name: "x", Type: "sop", BodyJSON: body})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("want ErrForbidden, got %v", err)
	}
}

func TestService_Create_ValidationOrder(t *testing.T) {
	// Auth passes; we check that body/name/type validation runs.
	s := NewService(nil, stubAuth{canWrite: true}, nil)
	_, err := s.Create(context.Background(), 1, 1, CreateInput{
		Name: "", Type: "sop", BodyJSON: json.RawMessage(`{"type":"doc"}`),
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty name: want ErrInvalidInput, got %v", err)
	}
	_, err = s.Create(context.Background(), 1, 1, CreateInput{
		Name: "ok", Type: "memo", BodyJSON: json.RawMessage(`{"type":"doc"}`),
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad type: want ErrInvalidInput, got %v", err)
	}
	_, err = s.Create(context.Background(), 1, 1, CreateInput{
		Name: "ok", Type: "sop", BodyJSON: json.RawMessage(`{}`),
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad body: want ErrInvalidInput, got %v", err)
	}
}
