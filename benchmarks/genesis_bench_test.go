package dsess_test

import (
	"errors"
	"testing"

	"github.com/bluespada/dsess"
)

type genesisBenchPayload struct {
	Text string `json:"text"`
}

func BenchmarkValidateGenesisContracts(b *testing.B) {
	storeDir := b.TempDir()
	contracts := []dsess.Contract{
		{Name: "bench.genesis", Version: 1, Prototype: genesisBenchPayload{}},
	}
	db, err := dsess.Open(storeDir, &dsess.Options{Contracts: contracts})
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	if err := db.Close(); err != nil {
		b.Fatalf("Close: %v", err)
	}
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if err := dsess.ValidateGenesisContracts(storeDir, contracts); err != nil {
			b.Fatalf("ValidateGenesisContracts: %v", err)
		}
	}
}

func BenchmarkValidateGenesisMismatch(b *testing.B) {
	storeDir := b.TempDir()
	storedContracts := []dsess.Contract{
		{Name: "bench.genesis", Version: 1, Prototype: genesisBenchPayload{}},
	}
	db, err := dsess.Open(storeDir, &dsess.Options{Contracts: storedContracts})
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	if err := db.Close(); err != nil {
		b.Fatalf("Close: %v", err)
	}
	mismatchContracts := []dsess.Contract{
		{Name: "bench.genesis", Version: 2, Prototype: genesisBenchPayload{}},
	}
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if err := dsess.ValidateGenesisContracts(storeDir, mismatchContracts); !errors.Is(err, dsess.ErrKindGenesisMismatch) {
			b.Fatalf("ValidateGenesisContracts mismatch error = %v, want ErrKindGenesisMismatch", err)
		}
	}
}
