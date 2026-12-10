package dsess_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/bluespada/dsess"
)

func buildBenchmarkFixture(b *testing.B, db *dsess.DB) {
	b.Helper()
	topics := []string{"alpha", "beta", "gamma", "delta"}
	for index := 0; index < 10000; index++ {
		key := fmt.Sprintf("item:%06d", index)
		payloadText := fmt.Sprintf(`{"title":"%s topic","index":%d}`, topics[index%len(topics)], index)
		if _, err := db.Set(key, json.RawMessage(payloadText)); err != nil {
			b.Fatalf("fixture set %s: %v", key, err)
		}
	}
}

func openBenchmarkMemoryDB(b *testing.B) *dsess.DB {
	b.Helper()
	db, err := dsess.OpenMemory(nil)
	if err != nil {
		b.Fatalf("OpenMemory: %v", err)
	}
	b.Cleanup(func() { db.Close() })
	buildBenchmarkFixture(b, db)
	return db
}

func BenchmarkAppendMemory_FR034(b *testing.B) {
	db := openBenchmarkMemoryDB(b)
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		key := fmt.Sprintf("bench:%d", index)
		if _, err := db.Set(key, json.RawMessage(`{"title":"alpha bench"}`)); err != nil {
			b.Fatalf("Set: %v", err)
		}
	}
}

func BenchmarkGetMemory_FR034(b *testing.B) {
	db := openBenchmarkMemoryDB(b)
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		key := fmt.Sprintf("item:%06d", index%10000)
		value, ok, err := db.Get(key)
		if err != nil || !ok || len(value) == 0 {
			b.Fatalf("Get %s = %s, %v, %v", key, value, ok, err)
		}
	}
}

func BenchmarkFindTextMemory_FR034(b *testing.B) {
	db := openBenchmarkMemoryDB(b)
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		hits, err := db.Find(dsess.FindQuery{Text: "alpha"})
		if err != nil {
			b.Fatalf("Find: %v", err)
		}
		if len(hits) == 0 {
			b.Fatal("Find alpha returned no hits")
		}
	}
}

func BenchmarkAppendDurable_FR034(b *testing.B) {
	db, err := dsess.Open(b.TempDir(), nil)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	defer db.Close()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		key := fmt.Sprintf("bench:%d", index)
		if _, err := db.Set(key, json.RawMessage(`{"title":"alpha bench"}`)); err != nil {
			b.Fatalf("Set: %v", err)
		}
	}
}

func BenchmarkGetDurable_FR034(b *testing.B) {
	db, err := dsess.Open(b.TempDir(), nil)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	defer db.Close()
	buildBenchmarkFixture(b, db)
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		key := fmt.Sprintf("item:%06d", index%10000)
		value, ok, err := db.Get(key)
		if err != nil || !ok || len(value) == 0 {
			b.Fatalf("Get %s = %s, %v, %v", key, value, ok, err)
		}
	}
}
