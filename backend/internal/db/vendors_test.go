package db

import (
	"strings"
	"testing"
)

func TestBuildVendorQuery_NoFilters(t *testing.T) {
	query, args := buildVendorQuery(VendorFilters{})
	if strings.Contains(query, "WHERE") {
		t.Errorf("expected no WHERE clause when no filters given, got: %s", query)
	}
	if len(args) != 0 {
		t.Errorf("expected 0 args when no filters given, got %d", len(args))
	}

}

func TestBuildVendorQuery_StatusOnly(t *testing.T) {
	query, args := buildVendorQuery(VendorFilters{Status: "Active"})
	if !strings.Contains(query, "status = ?") {
		t.Errorf("expected 'status = ?' in query, got: %s", query)
	}
	if len(args) != 1 || args[0] != "Active" {
		t.Errorf("expected args = [\"Active\"], got %v", args)

	}

}

func TestBuildVendorQuery_SearchOnly(t *testing.T) {
	query, args := buildVendorQuery(VendorFilters{Search: "steel"})

	if !strings.Contains(query, "LOWER(name) LIKE LOWER(?)") {
		t.Errorf("expected 'LOWER(name) LIKE LOWER(?)' in query, got: %s", query)
	}

	if len(args) != 1 || args[0] != "%steel%" {
		t.Errorf("expected args = [\"%%steel%%\"], got %v", args)
	}
}

func TestBuildVendorQuery_StatusAndSearchCombined(t *testing.T) {
	query, args := buildVendorQuery(VendorFilters{Status: "Active", Search: "steel"})
	if !strings.Contains(query, "status = ? AND LOWER(name) LIKE LOWER(?)") {
		t.Errorf("expected properly spaced WHERE clause, got: %s", query)
	}
	if len(args) != 2 || args[0] != "Active" || args[1] != "%steel%" {
		t.Errorf("expected args = [\"Active\", \"%%steel%%\"], got %v", args)
	}
}

func TestBuildVendorQuery_ArgOrderMatchesPlaceholderOrder(t *testing.T) {
	query, args := buildVendorQuery(VendorFilters{Status: "Inactive", Search: "metal"})
	// MySQL placeholders are positional (?), so the status condition must come first.
	idxStatus := strings.Index(query, "status = ?")
	idxName := strings.Index(query, "LOWER(name) LIKE LOWER(?)")
	if idxStatus == -1 || idxName == -1 || idxStatus > idxName {
		t.Fatalf("expected status condition before name condition, got: %s", query)
	}
	if strings.Count(query, "?") != len(args) {
		t.Fatalf("expected %d placeholders, got %d in: %s", len(args), strings.Count(query, "?"), query)
	}
	if args[0] != "Inactive" {
		t.Errorf("expected args[0] to be 'Inactive', got %v", args[0])
	}
	if args[1] != "%metal%" {
		t.Errorf("expected args[1] to be '%%metal%%', got %v", args[1])
	}
}

func TestBuildVendorQuery_AlwaysOrdersByName(t *testing.T) {
	query, _ := buildVendorQuery(VendorFilters{})
	if !strings.HasSuffix(strings.TrimSpace(query), "ORDER BY name") {
		t.Errorf("expected query to end with ORDER BY name, got: %s", query)
	}
}
