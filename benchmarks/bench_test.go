package dsess_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/bluespada/dsess"
)

func buildBenchmarkFixture(b *testing.B, db *dsess.DB) []string {
	b.Helper()
	topics := []string{"alpha", "beta", "gamma", "delta"}
	keys := make([]string, 0, 10000)
	for index := 0; index < 10000; index++ {
		key := fmt.Sprintf("item:%06d", index)
		payloadText := fmt.Sprintf(`{"title":"%s topic","index":%d}`, topics[index%len(topics)], index)
		if _, err := db.Set(key, json.RawMessage(payloadText)); err != nil {
			b.Fatalf("fixture set %s: %v", key, err)
		}
		keys = append(keys, key)
	}
	return keys
}

func buildBenchmarkKeys(prefix string, count int) []string {
	keys := make([]string, 0, count)
	for index := 0; index < count; index++ {
		keys = append(keys, fmt.Sprintf("%s:%d", prefix, index))
	}
	return keys
}

func openBenchmarkMemoryDB(b *testing.B) (*dsess.DB, []string) {
	b.Helper()
	db, err := dsess.OpenMemory(nil)
	if err != nil {
		b.Fatalf("OpenMemory: %v", err)
	}
	b.Cleanup(func() { db.Close() })
	keys := buildBenchmarkFixture(b, db)
	if err := db.SealActiveSegment(); err != nil {
		b.Fatalf("seal fixture: %v", err)
	}
	return db, keys
}

func BenchmarkAppendMemory_FR034(b *testing.B) {
	db, _ := openBenchmarkMemoryDB(b)
	keys := buildBenchmarkKeys("bench", 10000)
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if _, err := db.Set(keys[index%len(keys)], json.RawMessage(`{"title":"alpha bench"}`)); err != nil {
			b.Fatalf("Set: %v", err)
		}
	}
}

func BenchmarkGetMemory_FR034(b *testing.B) {
	db, keys := openBenchmarkMemoryDB(b)
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		key := keys[index%len(keys)]
		value, ok, err := db.Get(key, dsess.GetOptions{})
		if err != nil || !ok || len(value) == 0 {
			b.Fatalf("Get %s = %s, %v, %v", key, value, ok, err)
		}
	}
}

func BenchmarkFindTextMemory_FR034(b *testing.B) {
	db, _ := openBenchmarkMemoryDB(b)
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

func BenchmarkAppendBatchMemory_FR034(b *testing.B) {
	db, err := dsess.OpenMemory(&dsess.Options{Contracts: []dsess.Contract{
		{Name: "bench.task", Version: 1, Prototype: benchTaskPayload{}},
	}})
	if err != nil {
		b.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	inputs := make([]dsess.CellInput, 0, 100)
	for index := 0; index < 100; index++ {
		inputs = append(inputs, dsess.CellInput{Kind: "bench.task", Payload: json.RawMessage(`{"title":"batch","done":false,"priority":1}`)})
	}
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if _, err := db.AppendBatch(inputs); err != nil {
			b.Fatalf("AppendBatch: %v", err)
		}
	}
}

func BenchmarkAllMemory_FR034(b *testing.B) {
	db, _ := openBenchmarkMemoryDB(b)
	b.Run("All", func(b *testing.B) {
		for index := 0; index < b.N; index++ {
			cells, err := db.All(dsess.AllOptions{LeafPathOnly: true, Prefix: "item:"})
			if err != nil {
				b.Fatalf("All: %v", err)
			}
			if len(cells) != 10000 {
				b.Fatalf("All count = %d, want 10000", len(cells))
			}
		}
	})
	b.Run("Prefix", func(b *testing.B) {
		for index := 0; index < b.N; index++ {
			cells, err := db.All(dsess.AllOptions{LeafPathOnly: true, Prefix: "item:0001"})
			if err != nil {
				b.Fatalf("All prefix: %v", err)
			}
			if len(cells) == 0 {
				b.Fatal("All prefix returned no cells")
			}
		}
	})
}

func BenchmarkFindModesMemory_FR034(b *testing.B) {
	db, _ := openBenchmarkMemoryDB(b)
	b.Run("PrefixOnly", func(b *testing.B) {
		for index := 0; index < b.N; index++ {
			hits, err := db.Find(dsess.FindQuery{Prefix: "item:0001"})
			if err != nil {
				b.Fatalf("Find prefix: %v", err)
			}
			if len(hits) == 0 {
				b.Fatal("Find prefix returned no hits")
			}
		}
	})
	b.Run("KindOnly", func(b *testing.B) {
		for index := 0; index < b.N; index++ {
			hits, err := db.Find(dsess.FindQuery{Kind: "kv.set"})
			if err != nil {
				b.Fatalf("Find kind: %v", err)
			}
			if len(hits) != 10000 {
				b.Fatalf("Find kind hits = %d, want 10000", len(hits))
			}
		}
	})
	b.Run("TextLimit10", func(b *testing.B) {
		for index := 0; index < b.N; index++ {
			hits, err := db.Find(dsess.FindQuery{Text: "alpha", Limit: 10})
			if err != nil {
				b.Fatalf("Find limit: %v", err)
			}
			if len(hits) != 10 {
				b.Fatalf("Find limit hits = %d, want 10", len(hits))
			}
		}
	})
	b.Run("TextPlusPrefix", func(b *testing.B) {
		for index := 0; index < b.N; index++ {
			hits, err := db.Find(dsess.FindQuery{Text: "alpha", Prefix: "item:000"})
			if err != nil {
				b.Fatalf("Find text prefix: %v", err)
			}
			if len(hits) == 0 {
				b.Fatal("Find text plus prefix returned no hits")
			}
		}
	})
}

func BenchmarkRewindMemory_FR034(b *testing.B) {
	db, err := dsess.OpenMemory(nil)
	if err != nil {
		b.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	var midRef dsess.Ref
	var tipRef dsess.Ref
	for index := 0; index < 10000; index++ {
		key := fmt.Sprintf("item:%06d", index)
		payloadText := fmt.Sprintf(`{"title":"alpha topic","index":%d}`, index)
		ref, err := db.Set(key, json.RawMessage(payloadText))
		if err != nil {
			b.Fatalf("fixture set %s: %v", key, err)
		}
		if index == 5000 {
			midRef = ref
		}
		tipRef = ref
	}
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if index%2 == 0 {
			if err := db.Rewind(midRef); err != nil {
				b.Fatalf("Rewind mid: %v", err)
			}
		} else {
			if err := db.Rewind(tipRef); err != nil {
				b.Fatalf("Rewind tip: %v", err)
			}
		}
	}
}

func BenchmarkAppendDurable_FR034(b *testing.B) {
	db, err := dsess.Open(b.TempDir(), nil)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	defer db.Close()
	keys := buildBenchmarkKeys("bench", 10000)
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if _, err := db.Set(keys[index%len(keys)], json.RawMessage(`{"title":"alpha bench"}`)); err != nil {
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
	keys := buildBenchmarkFixture(b, db)
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		key := keys[index%len(keys)]
		value, ok, err := db.Get(key, dsess.GetOptions{})
		if err != nil || !ok || len(value) == 0 {
			b.Fatalf("Get %s = %s, %v, %v", key, value, ok, err)
		}
	}
}

func BenchmarkSealAndReopenDurable_FR034(b *testing.B) {
	b.Run("Seal", func(b *testing.B) {
		db, err := dsess.Open(b.TempDir(), nil)
		if err != nil {
			b.Fatalf("Open: %v", err)
		}
		defer db.Close()
		cellCounter := 0
		b.ResetTimer()
		for index := 0; index < b.N; index++ {
			for cellIndex := 0; cellIndex < 500; cellIndex++ {
				key := fmt.Sprintf("seal:%d", cellCounter)
				cellCounter++
				if _, err := db.Set(key, json.RawMessage(`{"title":"alpha seal"}`)); err != nil {
					b.Fatalf("Set: %v", err)
				}
			}
			if err := db.SealActiveSegment(); err != nil {
				b.Fatalf("SealActiveSegment: %v", err)
			}
		}
	})
	b.Run("Reopen", func(b *testing.B) {
		storeDir := b.TempDir()
		db, err := dsess.Open(storeDir, nil)
		if err != nil {
			b.Fatalf("Open: %v", err)
		}
		buildBenchmarkFixture(b, db)
		if err := db.SealActiveSegment(); err != nil {
			b.Fatalf("SealActiveSegment: %v", err)
		}
		if err := db.Close(); err != nil {
			b.Fatalf("Close: %v", err)
		}
		b.ResetTimer()
		for index := 0; index < b.N; index++ {
			func() {
				reopenedDB, err := dsess.Open(storeDir, nil)
				if err != nil {
					b.Fatalf("reopen: %v", err)
				}
				defer reopenedDB.Close()
				b.StopTimer()
				value, ok, err := reopenedDB.Get("item:000001", dsess.GetOptions{})
				if err != nil || !ok || len(value) == 0 {
					b.Fatalf("Get after reopen = %s, %v, %v", value, ok, err)
				}
				reopenedDB.Close()
				b.StartTimer()
			}()
		}
	})
}
