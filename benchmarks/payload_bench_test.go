package dsess_test

import (
	"encoding/json"
	"testing"

	"github.com/bluespada/dsess"
)

type payloadBenchDetailPayload struct {
	Label string `json:"label"`
}

type payloadBenchPayload struct {
	Title  string                    `json:"title"`
	Count  int                       `json:"count"`
	Done   bool                      `json:"done"`
	Detail payloadBenchDetailPayload `json:"detail"`
}

func BenchmarkAppendContractConformance(b *testing.B) {
	db, err := dsess.OpenMemory(&dsess.Options{Contracts: []dsess.Contract{
		{Name: "bench.payload", Version: 1, Prototype: payloadBenchPayload{}},
	}})
	if err != nil {
		b.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	payload := json.RawMessage(`{"title":"bench","count":7,"done":false,"detail":{"label":"alpha"}}`)
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if _, err := db.Append("bench.payload", payload); err != nil {
			b.Fatalf("Append: %v", err)
		}
	}
}
