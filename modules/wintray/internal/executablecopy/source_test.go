package executablecopy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSourceRequiresRecordForThisExactCopy(t *testing.T) {
	for _, tc := range []struct {
		name, record, image string
		want                bool
	}{
		{"grant", "grant.json", "runtime.exe", true},
		{"launch", "launch.json", "runtime.exe", true},
		{"service using identical binary", "grant.json", "other.exe", false},
		{"traversal", "grant.json", "../runtime.exe", false},
		{"missing record", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			original := filepath.Join(dir, "app.exe")
			actual := filepath.Join(dir, "runtime.exe")
			for _, p := range []string{original, actual} {
				if err := os.WriteFile(p, []byte("application bytes"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.record != "" {
				raw, _ := json.Marshal(map[string]string{"image": tc.image, "source": original})
				if err := os.WriteFile(filepath.Join(dir, tc.record), raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			got := Source(actual)
			if (got == original) != tc.want || (!tc.want && got != "") {
				t.Fatalf("Source=%q, want match=%t", got, tc.want)
			}
			if tc.want {
				// Same size update: both the negative and positive hash cache must expire.
				// Hosted Windows clocks can return the same time on consecutive
				// writes. Give each mutation a distinct observable cache key.
				base := time.Now().Truncate(time.Second)
				for i, data := range []string{"changed app bytes", "application bytes"} {
					if err := os.WriteFile(original, []byte(data), 0600); err != nil {
						t.Fatal(err)
					}
					stamp := base.Add(time.Duration(i+1) * time.Second)
					if err := os.Chtimes(original, stamp, stamp); err != nil {
						t.Fatal(err)
					}
					if got := Source(actual); (got == original) != (data == "application bytes") {
						t.Fatalf("stale identity after source update: %q", got)
					}
				}
			}
		})
	}
}
