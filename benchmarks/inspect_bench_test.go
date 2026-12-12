package dsess_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/bluespada/dsess"
)

func BenchmarkInspectBatchStores_FR009(b *testing.B) {
	parentDir := b.TempDir()
	const storeCount = 512
	dirs := make([]string, 0, storeCount)
	for index := 0; index < storeCount; index++ {
		dir := filepath.Join(parentDir, fmt.Sprintf("store-%04d", index))
		db, err := dsess.Open(dir, nil)
		if err != nil {
			b.Fatalf("Open bench store: %v", err)
		}
		if _, err := db.Set("k", json.RawMessage(`"v"`)); err != nil {
			b.Fatalf("Set bench store: %v", err)
		}
		if err := db.Close(); err != nil {
			b.Fatalf("Close bench store: %v", err)
		}
		dirs = append(dirs, dir)
	}
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		results := dsess.Inspect(dirs, nil)
		if len(results) != storeCount {
			b.Fatalf("Inspect batch results = %d entries, want %d format 4 stores", len(results), storeCount)
		}
		for _, result := range results {
			if result.Format != 4 {
				b.Fatalf("Inspect batch result format = %d, want 4 for every store", result.Format)
			}
		}
	}
}
