package verify_test

import (
	"testing"

	"ingestqc/internal/manifest"
	"ingestqc/internal/members"
	"ingestqc/internal/verify"
)

func testItem(id, title, author string) manifest.Item {
	return manifest.Item{
		ID:                id,
		Author:            author,
		Title:             title,
		Year:              "2024",
		ExhibitionSession: "第十四届全国美展",
		CopyrightStatus:   manifest.CopyrightAuthorized,
		FilePath:          id + ".tif",
		ExpectedHash:      "abc123",
	}
}

func TestVerify_Valid(t *testing.T) {
	db := &members.Database{
		Members: []members.Member{{ID: "M1", Name: "张三"}},
	}
	v := verify.NewVerifier(db)
	res := v.Verify(testItem("A1", "春风图", "张三"))

	if !res.Valid {
		t.Errorf("expected valid, got errors: %v", res.FieldErrors)
	}
	if !res.AuthorMatched {
		t.Error("expected author to match")
	}
	if res.IsDuplicate {
		t.Error("expected not duplicate")
	}
}

func TestVerify_MissingFields(t *testing.T) {
	v := verify.NewVerifier(members.Empty())
	item := manifest.Item{
		ID:              "A2",
		CopyrightStatus: manifest.CopyrightAuthorized,
		ExpectedHash:    "abc",
	}
	res := v.Verify(item)

	if res.Valid {
		t.Error("expected invalid for missing fields")
	}
	fields := map[string]bool{}
	for _, fe := range res.FieldErrors {
		fields[fe.Field] = true
	}
	for _, required := range []string{"author", "title", "year", "exhibition_session", "file_path"} {
		if !fields[required] {
			t.Errorf("expected error for field %s", required)
		}
	}
}

func TestVerify_Duplicate(t *testing.T) {
	v := verify.NewVerifier(members.Empty())
	v.Verify(testItem("A1", "春风图", "张三"))
	res := v.Verify(testItem("A2", "春风图", "张三"))

	if !res.IsDuplicate {
		t.Error("expected duplicate")
	}
	if res.DuplicateOf != "A1" {
		t.Errorf("expected duplicate of A1, got %s", res.DuplicateOf)
	}
	if res.Valid {
		t.Error("expected invalid for duplicate")
	}
}

func TestVerify_SameTitleDifferentAuthor(t *testing.T) {
	v := verify.NewVerifier(members.Empty())
	v.Verify(testItem("A1", "山水图", "张三"))
	res := v.Verify(testItem("A2", "山水图", "李四"))

	if res.IsDuplicate {
		t.Error("should not be duplicate (different author)")
	}
	if len(res.Warnings) == 0 {
		t.Error("expected warning for same title different author")
	}
}

func TestVerify_AuthorNotMatched(t *testing.T) {
	db := &members.Database{
		Members: []members.Member{{ID: "M1", Name: "张三"}},
	}
	v := verify.NewVerifier(db)
	res := v.Verify(testItem("A1", "春风图", "王五"))

	if res.AuthorMatched {
		t.Error("expected author not matched")
	}
	if len(res.Warnings) == 0 {
		t.Error("expected warning for unmatched author")
	}
}
