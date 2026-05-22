package team

import (
	"context"
	"strings"
	"testing"
)

// These tests cover the validation branches of the service that reject bad
// inputs BEFORE touching the repository. The happy path is exercised by the
// repository integration test against a real database.

func TestService_Create_rejectsInvalidInput(t *testing.T) {
	s := NewService(nil) // repo intentionally unused; validation runs first

	cases := []struct {
		name string
		in   CreateInput
	}{
		{"empty name", CreateInput{Name: ""}},
		{"name too long", CreateInput{Name: strings.Repeat("a", 151)}},
		{"description too long", CreateInput{Name: "ok", Description: ptr(strings.Repeat("d", 2001))}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := s.Create(context.Background(), 1, c.in); err == nil {
				t.Errorf("expected validation error for %q, got nil", c.name)
			}
		})
	}
}

func TestService_Update_rejectsInvalidInput(t *testing.T) {
	s := NewService(nil)

	tooLongName := strings.Repeat("a", 151)
	tooLongDesc := strings.Repeat("d", 2001)
	cases := []struct {
		name string
		in   UpdateInput
	}{
		{"name too long", UpdateInput{Name: &tooLongName}},
		{"description too long", UpdateInput{Description: &tooLongDesc}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := s.Update(context.Background(), 1, c.in); err == nil {
				t.Errorf("expected validation error for %q, got nil", c.name)
			}
		})
	}
}

func ptr(s string) *string { return &s }
