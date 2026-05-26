package mention

import "testing"

const sampleBody = `{
 "type": "doc",
 "content": [
   {"type": "paragraph", "content": [
     {"type": "text", "text": "Halo "},
     {"type": "mention", "attrs": {"user_id": 12, "label": "sari"}},
     {"type": "text", "text": " tolong cek "},
     {"type": "mention", "attrs": {"user_id": 18, "label": "budi"}}
   ]},
   {"type": "paragraph", "content": [
     {"type": "mention", "attrs": {"user_id": 12, "label": "sari"}}
   ]}
 ]
}`

func TestExtract_UniqueUsers(t *testing.T) {
	ids, err := ExtractMentionedUserIDs([]byte(sampleBody))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(ids) != 2 {
		t.Fatalf("len=%d want 2 (deduped)", len(ids))
	}
	if !(ids[0] == 12 && ids[1] == 18) && !(ids[0] == 18 && ids[1] == 12) {
		t.Fatalf("unexpected ids: %v", ids)
	}
}

func TestExtract_EmptyDoc(t *testing.T) {
	ids, err := ExtractMentionedUserIDs([]byte(`{"type":"doc","content":[]}`))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("expected empty, got %v", ids)
	}
}

func TestExtract_InvalidJSON(t *testing.T) {
	if _, err := ExtractMentionedUserIDs([]byte("not-json")); err == nil {
		t.Fatalf("expected error")
	}
}

func TestExtractSnippet(t *testing.T) {
	s, err := ExtractSnippet([]byte(sampleBody), 50)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if s != "Halo @sari tolong cek @budi\n@sari" {
		t.Fatalf("snippet=%q", s)
	}
}

func TestExtractSnippet_MultiParagraph(t *testing.T) {
	body := `{"type":"doc","content":[
	  {"type":"paragraph","content":[{"type":"text","text":"Lihat progress minggu ini."}]},
	  {"type":"paragraph","content":[{"type":"mention","attrs":{"user_id":7,"label":"reviewer"}},{"type":"text","text":" cek ini"}]}
	]}`
	s, err := ExtractSnippet([]byte(body), 200)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	want := "Lihat progress minggu ini.\n@reviewer cek ini"
	if s != want {
		t.Fatalf("snippet=%q want %q", s, want)
	}
}

func TestExtractSnippet_Truncates(t *testing.T) {
	long := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` +
		"abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKLMNOP" + `"}]}]}`
	s, err := ExtractSnippet([]byte(long), 10)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if s != "abcdefghij…" {
		t.Fatalf("snippet=%q", s)
	}
}

func TestExtract_MalformedMention(t *testing.T) {
	body := `{"type":"doc","content":[{"type":"paragraph","content":[
	  {"type":"mention","attrs":{"user_id":"abc","label":"x"}},
	  {"type":"mention","attrs":{"user_id":0}},
	  {"type":"mention","attrs":{"label":"noid"}},
	  {"type":"mention"}
	]}]}`
	ids, err := ExtractMentionedUserIDs([]byte(body))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("expected 0 IDs from all-malformed input, got %v", ids)
	}
}
