package settings

import (
	"path/filepath"
	"testing"
)

func TestAutomaticUpdatesDefaultOffAndPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	value := store.Snapshot()
	if value.AutoUpdate {
		t.Fatal("automatic updates enabled by default")
	}
	value.AutoUpdate = true
	if _, err = store.Save(value); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil || !reopened.Snapshot().AutoUpdate {
		t.Fatalf("preference lost: %v", err)
	}
}
