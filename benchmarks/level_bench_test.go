package dsess_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/bluespada/dsess"
)

func BenchmarkSealCreatesUUIDLevelSegment(b *testing.B) {
	db, err := dsess.Open(b.TempDir(), &dsess.Options{SealCells: 1})
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	defer db.Close()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		key := fmt.Sprintf("level:%d", index)
		if _, err := db.Set(key, json.RawMessage(`{"title":"alpha level"}`)); err != nil {
			b.Fatalf("Set: %v", err)
		}
	}
}
