package dsess_test

import (
	"encoding/json"
	"testing"

	"github.com/bluespada/dsess"
)

func BenchmarkGetConsumedAware(b *testing.B) {
	db, err := dsess.OpenMemory(nil)
	if err != nil {
		b.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	if _, err := db.Set("bench:key", json.RawMessage(`"old"`)); err != nil {
		b.Fatalf("Set old: %v", err)
	}
	latestRef, err := db.Set("bench:key", json.RawMessage(`"new"`))
	if err != nil {
		b.Fatalf("Set new: %v", err)
	}
	if _, err := db.Consume(latestRef); err != nil {
		b.Fatalf("Consume: %v", err)
	}
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		value, ok, err := db.Get("bench:key", dsess.GetOptions{})
		if err != nil || !ok || string(value) != `"old"` {
			b.Fatalf("Get consumed-aware bench = %s, %v, %v, want old", value, ok, err)
		}
	}
}
