package dsess_test

import (
	"testing"

	"github.com/bluespada/dsess"
)

type benchNotePayload struct {
	Text string `json:"text"`
}

type benchTaskPayload struct {
	Title    string `json:"title"`
	Done     bool   `json:"done"`
	Priority int    `json:"priority"`
}

func BenchmarkCanonicalizeContracts(b *testing.B) {
	representativeContracts := []dsess.Contract{
		{Name: "bench.note", Version: 1, Prototype: benchNotePayload{}},
		{Name: "bench.task", Version: 1, Prototype: benchTaskPayload{}},
		{Name: "bench.alpha", Version: 2, Prototype: benchNotePayload{}},
	}
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		db, err := dsess.OpenMemory(&dsess.Options{Contracts: representativeContracts})
		if err != nil {
			b.Fatalf("OpenMemory: %v", err)
		}
		if err := db.Close(); err != nil {
			b.Fatalf("Close: %v", err)
		}
	}
}
