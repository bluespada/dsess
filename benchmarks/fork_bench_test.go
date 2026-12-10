package dsess_test

import (
	"encoding/json"
	"testing"

	"github.com/bluespada/dsess"
)

func BenchmarkFork(b *testing.B) {
	db, err := dsess.Open(b.TempDir(), nil)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("forkbench", json.RawMessage(`{"title":"alpha fork"}`)); err != nil {
		b.Fatalf("Set forkbench: %v", err)
	}
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if err := db.ForkLeaf(nil); err != nil {
			b.Fatalf("ForkLeaf: %v", err)
		}
	}
}
