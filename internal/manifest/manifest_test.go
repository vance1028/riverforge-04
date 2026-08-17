package manifest_test

import (
	"path/filepath"
	"testing"

	"ingestqc/internal/manifest"
)

func TestParse_Valid(t *testing.T) {
	data := []byte(`{
		"batch_id": "BATCH-001",
		"items": [
			{
				"id": "ART-001",
				"author": "张三",
				"title": "春风图",
				"year": "2024",
				"exhibition_session": "第十四届全国美展",
				"copyright_status": "authorized",
				"file_path": "art1.tif",
				"expected_hash": "abc123",
				"expected_size_bytes": 1024
			}
		]
	}`)
	m, err := manifest.Parse(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.BatchID != "BATCH-001" {
		t.Errorf("expected BATCH-001, got %s", m.BatchID)
	}
	if len(m.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(m.Items))
	}
	if m.Items[0].Author != "张三" {
		t.Errorf("expected author 张三, got %s", m.Items[0].Author)
	}
}

func TestParse_EmptyItems(t *testing.T) {
	data := []byte(`{"batch_id": "B1", "items": []}`)
	_, err := manifest.Parse(data)
	if err == nil {
		t.Fatal("expected error for empty items")
	}
}

func TestParse_DuplicateIDs(t *testing.T) {
	data := []byte(`{
		"batch_id": "B1",
		"items": [
			{"id": "ART-001", "title": "A", "file_path": "a.tif"},
			{"id": "ART-001", "title": "B", "file_path": "b.tif"}
		]
	}`)
	_, err := manifest.Parse(data)
	if err == nil {
		t.Fatal("expected error for duplicate IDs")
	}
}

func TestNormalizeHash(t *testing.T) {
	cases := []struct{ in, want string }{
		{"sha256:abcdef", "abcdef"},
		{"SHA256:ABCDEF", "ABCDEF"},
		{"sha512:deadbeef", "deadbeef"},
		{"plainhash", "plainhash"},
		{"  sha256:spaced  ", "spaced"},
	}
	for _, tc := range cases {
		got := manifest.NormalizeHash(tc.in)
		if got != tc.want {
			t.Errorf("NormalizeHash(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFindByID(t *testing.T) {
	m := &manifest.Manifest{
		BatchID: "B1",
		Items: []manifest.Item{
			{ID: "A1", Title: "First"},
			{ID: "A2", Title: "Second"},
		},
	}
	item, ok := m.FindByID("A2")
	if !ok {
		t.Fatal("expected to find A2")
	}
	if item.Title != "Second" {
		t.Errorf("expected Second, got %s", item.Title)
	}
	if _, ok := m.FindByID("A3"); ok {
		t.Fatal("expected not to find A3")
	}
}

func TestLoad_FileNotFound(t *testing.T) {
	_, err := manifest.Load(filepath.Join(t.TempDir(), "nonexistent.json"))
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
}
