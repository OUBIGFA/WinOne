package core

import "testing"

func TestSavedEditMergesChangedListMembershipByIdentity(t *testing.T) {
	before := map[string]any{"providers": []any{map[string]any{"id": "one", "name": "One", "models": []any{"a"}}, map[string]any{"id": "two", "name": "Two"}}}
	current := map[string]any{"providers": []any{map[string]any{"id": "new", "name": "New"}, map[string]any{"id": "one", "name": "Renamed", "models": []any{"a"}}}}
	saved := CopyEdit(before)
	saved["providers"].([]any)[0].(map[string]any)["models"] = []any{"a", "b"}
	next := SavedEdit(before, current, saved)["providers"].([]any)
	if len(next) != 2 || next[0].(map[string]any)["id"] != "new" || next[1].(map[string]any)["name"] != "Renamed" || len(next[1].(map[string]any)["models"].([]any)) != 2 {
		t.Fatalf("add/remove/reorder lost a later edit or a returned catalog: %+v", next)
	}
}

func TestSavedEditKeepsLatestInputAndReturnedRevision(t *testing.T) {
	submitted := map[string]any{"revision": 4, "name": "first", "enabled": true, "future": "kept", "providers": []any{map[string]any{"id": "one", "name": "old", "models": []any{"a"}}}}
	current := CopyEdit(submitted)
	current["name"] = "latest"
	current["providers"].([]any)[0].(map[string]any)["name"] = "new"
	saved := CopyEdit(submitted)
	saved["revision"] = 5
	saved["providers"].([]any)[0].(map[string]any)["models"] = []any{"a", "b"}
	next := SavedEdit(submitted, current, saved)
	if next["revision"] != float64(5) || next["name"] != "latest" || next["future"] != "kept" {
		t.Fatalf("lost document fields: %+v", next)
	}
	provider := next["providers"].([]any)[0].(map[string]any)
	if provider["name"] != "new" || len(provider["models"].([]any)) != 2 {
		t.Fatalf("lost catalog or later edit: %+v", provider)
	}
	if submitted["name"] != "first" {
		t.Fatal("request snapshot was mutated")
	}
}

func TestSavedEditPreservesDeletionAndClearedOptionalValues(t *testing.T) {
	before := map[string]any{"revision": 1, "optional": "text", "items": []any{"a", "b"}, "options": map[string]any{"enabled": true}}
	current := CopyEdit(before)
	delete(current, "optional")
	current["items"] = []any{}
	current["options"] = nil
	saved := CopyEdit(before)
	saved["revision"] = 2
	next := SavedEdit(before, current, saved)
	if _, exists := next["optional"]; exists || len(next["items"].([]any)) != 0 || next["options"] != nil || next["revision"] != float64(2) {
		t.Fatalf("lost cleared values: %+v", next)
	}
}
