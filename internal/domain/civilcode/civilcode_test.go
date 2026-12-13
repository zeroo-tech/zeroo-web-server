package civilcode

import "testing"

func TestAncestors(t *testing.T) {
	chain := Ancestors("110101")
	if len(chain) != 3 {
		t.Fatalf("expected 3 levels (11/1101/110101), got %d: %+v", len(chain), chain)
	}
	if chain[0].Code != "11" || chain[1].Code != "1101" || chain[2].Code != "110101" {
		t.Fatalf("unexpected chain: %+v", chain)
	}
	if chain[2].Name != "东城区" {
		t.Fatalf("unexpected name: %q", chain[2].Name)
	}
	if got := Ancestors("999999"); got != nil {
		t.Fatalf("unknown code should return nil, got %+v", got)
	}
}

func TestGetAllChildAndDescription(t *testing.T) {
	provs := GetAllChild("")
	if len(provs) == 0 {
		t.Fatal("expected provinces under empty parent")
	}
	if got := GetDescription("110101"); got != "东城区" {
		t.Fatalf("unexpected description: %q", got)
	}
	children := GetAllChild("11")
	if len(children) == 0 {
		t.Fatal("expected children of 11")
	}
}
