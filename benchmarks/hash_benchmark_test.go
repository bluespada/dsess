package dsess_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/bluespada/dsess"
)

func BenchmarkComputeCellHash_FR007(b *testing.B) {
	fixedCell := &dsess.Cell{
		ID:        "0123456789abcdef0123456789abcdef",
		ParentID:  "fedcba9876543210fedcba9876543210",
		Seq:       "7",
		Timestamp: time.Unix(0, 0).UTC(),
		Kind:      "kv.set",
		Payload:   json.RawMessage(`{"key":"alpha","value":1}`),
		Deps:      []dsess.Ref{"dep-one", "dep-two"},
		Consumes:  []dsess.Ref{"consume-one"},
	}
	var digest string
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		digest = dsess.ComputeCellHash(fixedCell)
	}
	b.StopTimer()
	if len(digest) != 64 {
		b.Fatalf("ComputeCellHash digest length = %d, want 64", len(digest))
	}
}
