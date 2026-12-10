package dsess_test

import (
	"encoding/json"
	"testing"

	"github.com/bluespada/dsess"
)

func BenchmarkConsume(b *testing.B) {
	db, err := dsess.OpenMemory(&dsess.Options{Contracts: []dsess.Contract{
		{Name: "bench.task", Version: 1, Prototype: benchTaskPayload{}},
	}})
	if err != nil {
		b.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		taskRef, err := db.Append("bench.task", json.RawMessage(`{"title":"consume task","done":false,"priority":1}`))
		if err != nil {
			b.Fatalf("Append task: %v", err)
		}
		if _, err := db.Consume(taskRef); err != nil {
			b.Fatalf("Consume task: %v", err)
		}
	}
}
