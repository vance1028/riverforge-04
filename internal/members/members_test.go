package members_test

import (
	"testing"

	"ingestqc/internal/members"
)

func TestLookup_ExactMatch(t *testing.T) {
	db := &members.Database{
		Members: []members.Member{
			{ID: "M001", Name: "张三", Title: "一级美术师", Affiliation: "中国美院"},
			{ID: "M002", Name: "李四", Title: "教授", Affiliation: "中央美院"},
		},
	}
	m, ok := db.Lookup("张三")
	if !ok {
		t.Fatal("expected to find 张三")
	}
	if m.ID != "M001" {
		t.Errorf("expected M001, got %s", m.ID)
	}

	if _, ok := db.Lookup("王五"); ok {
		t.Fatal("expected not to find 王五")
	}
}

func TestLookup_CaseInsensitive(t *testing.T) {
	db := &members.Database{
		Members: []members.Member{{ID: "M001", Name: "  Zhang San  "}},
	}
	m, ok := db.Lookup("zhang san")
	if !ok {
		t.Fatal("expected case-insensitive and trimmed match")
	}
	if m.ID != "M001" {
		t.Errorf("expected M001, got %s", m.ID)
	}
}

func TestMatch_Suggestions(t *testing.T) {
	db := &members.Database{
		Members: []members.Member{
			{ID: "M001", Name: "张三丰"},
			{ID: "M002", Name: "张三"},
		},
	}
	res := db.Match("张三")
	if !res.Found {
		t.Fatal("expected exact match for 张三")
	}
	if res.Member.ID != "M002" {
		t.Errorf("expected M002, got %s", res.Member.ID)
	}

	res = db.Match("张")
	if res.Found {
		t.Fatal("expected no exact match for 张")
	}
	if len(res.Suggestions) != 2 {
		t.Errorf("expected 2 suggestions, got %d", len(res.Suggestions))
	}
}
