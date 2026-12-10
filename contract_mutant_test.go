package dsess

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type omitEmptyContractPayload struct {
	Value string `json:"value,omitempty"`
}

type pointerFieldContractPayload struct {
	Value *string `json:"value"`
}

type byteSliceContractPayload struct {
	Value []byte `json:"value"`
}

type timeFieldContractPayload struct {
	Value time.Time `json:"value"`
}

type rawMessageContractPayload struct {
	Value json.RawMessage `json:"value"`
}

type pointerEmbeddedOuterContractPayload struct {
	*embeddedInnerContractPayload
	Outer string `json:"outer"`
}

type explicitEmbeddedContractPayload struct {
	embeddedInnerContractPayload `json:"inner"`
	Outer                        string `json:"outer"`
}

func duplicateJSONPrototypeForTest() any {
	duplicateType := reflect.StructOf([]reflect.StructField{
		{Name: "First", Type: reflect.TypeOf(""), Tag: `json:"same"`},
		{Name: "Second", Type: reflect.TypeOf(""), Tag: `json:"same"`},
	})
	return reflect.New(duplicateType).Elem().Interface()
}

type duplicateEmbeddedInnerContractPayload struct {
	Shared string `json:"shared"`
}

type duplicateEmbeddedOuterContractPayload struct {
	duplicateEmbeddedInnerContractPayload
	Shared string `json:"shared"`
}

type emptyPrototypeContractPayload struct {
}

func TestShouldRejectContractWhenNameIsEmpty_FR002(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "", Version: 1, Prototype: simpleContractPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "contract name must not be empty") {
		t.Fatalf("canonicalize empty name error = %v, want contract name must not be empty", err)
	}
}

func TestShouldRejectContractWhenVersionIsZero_FR002(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "version.zero", Version: 0, Prototype: simpleContractPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `contract "version.zero" version must be at least 1: 0`) {
		t.Fatalf("canonicalize version zero error = %v, want version at least 1", err)
	}
}

func TestShouldRejectContractWhenVersionIsNegative_FR002(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "version.negative", Version: -2, Prototype: simpleContractPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `contract "version.negative" version must be at least 1: -2`) {
		t.Fatalf("canonicalize negative version error = %v, want version at least 1", err)
	}
}

func TestShouldRejectDuplicateContractNamesWhenDeclaredTwice_FR002(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "duplicate.kind", Version: 1, Prototype: simpleContractPayload{}},
		{Name: "duplicate.kind", Version: 1, Prototype: simpleContractPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `contract "duplicate.kind" is declared more than once`) {
		t.Fatalf("canonicalize duplicate name error = %v, want declared more than once", err)
	}
}

func TestShouldRejectReservedGenesisContractWhenSuppliedByCaller_FR002(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "genesis", Version: 1, Prototype: simpleContractPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `contract "genesis" is reserved for a builtin kind`) {
		t.Fatalf("canonicalize reserved genesis error = %v, want reserved builtin", err)
	}
}

func TestShouldRejectReservedKVSetContractWhenSuppliedByCaller_FR002(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "kv.set", Version: 1, Prototype: simpleContractPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `contract "kv.set" is reserved for a builtin kind`) {
		t.Fatalf("canonicalize reserved kv.set error = %v, want reserved builtin", err)
	}
}

func TestShouldRejectReservedKVDeleteContractWhenSuppliedByCaller_FR002(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "kv.delete", Version: 1, Prototype: simpleContractPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `contract "kv.delete" is reserved for a builtin kind`) {
		t.Fatalf("canonicalize reserved kv.delete error = %v, want reserved builtin", err)
	}
}

func TestShouldRejectReservedPositionContractWhenSuppliedByCaller_FR002(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "position", Version: 1, Prototype: simpleContractPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `contract "position" is reserved for a builtin kind`) {
		t.Fatalf("canonicalize reserved position error = %v, want reserved builtin", err)
	}
}

func TestShouldRejectReservedConsumeContractWhenSuppliedByCaller_FR002(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "consume", Version: 1, Prototype: simpleContractPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `contract "consume" is reserved for a builtin kind`) {
		t.Fatalf("canonicalize reserved consume error = %v, want reserved builtin", err)
	}
}

func TestShouldRejectContractWhenPrototypeIsNil_FR005(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "nil.prototype", Version: 1, Prototype: nil},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `prototype must not be nil`) {
		t.Fatalf("canonicalize nil prototype error = %v, want prototype must not be nil", err)
	}
}

func TestShouldRejectContractWhenPrototypeIsNotStruct_FR005(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "int.prototype", Version: 1, Prototype: 42},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `prototype must be a struct, got int`) {
		t.Fatalf("canonicalize int prototype error = %v, want prototype must be a struct", err)
	}
}

func TestShouldRejectContractWhenPrototypeIsPointerToNonStruct_FR005(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "int.pointer.prototype", Version: 1, Prototype: new(int)},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `prototype must be a struct, got *int`) {
		t.Fatalf("canonicalize pointer to int prototype error = %v, want prototype must be a struct", err)
	}
}

func TestShouldRejectDuplicateJSONNamesWhenPrototypeDeclaresDuplicates_FR005(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "duplicate.json", Version: 1, Prototype: duplicateJSONPrototypeForTest()},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `duplicate JSON field name "same"`) {
		t.Fatalf("canonicalize duplicate JSON error = %v, want duplicate JSON field name same", err)
	}
}

func TestShouldRejectDuplicateJSONNamesWhenEmbeddedFieldCollides_FR005(t *testing.T) {
	_, err := canonicalizeContracts([]Contract{
		{Name: "duplicate.embedded", Version: 1, Prototype: duplicateEmbeddedOuterContractPayload{}},
	})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `duplicate JSON field name "shared"`) {
		t.Fatalf("canonicalize embedded duplicate JSON error = %v, want duplicate JSON field name shared", err)
	}
}

func TestShouldMarkOmitEmptyFieldNotRequiredWhenTagHasOmitEmpty_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "omitempty.kind", Version: 1, Prototype: omitEmptyContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "omitempty.kind")
	if len(stored.Fields) != 1 {
		t.Fatalf("omitempty.kind field count = %d, want 1", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "value", Category: "string", Required: false, Nullable: false}) {
		t.Fatalf("omitempty.kind fields[0] = %+v, want value string not-required non-nullable", stored.Fields[0])
	}
}

func TestShouldMarkPointerFieldNullableAndNotRequiredWhenFieldIsPointer_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "pointer.kind", Version: 1, Prototype: pointerFieldContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "pointer.kind")
	if len(stored.Fields) != 1 {
		t.Fatalf("pointer.kind field count = %d, want 1", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "value", Category: "string", Required: false, Nullable: true}) {
		t.Fatalf("pointer.kind fields[0] = %+v, want value string not-required nullable", stored.Fields[0])
	}
}

func TestShouldMarkSliceFieldNullableAndNotRequiredWhenFieldIsSlice_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "slice.kind", Version: 1, Prototype: struct {
			Value []string `json:"value"`
		}{}},
	})
	stored := findStoredContractForTest(t, contractSet, "slice.kind")
	if len(stored.Fields) != 1 {
		t.Fatalf("slice.kind field count = %d, want 1", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "value", Category: "array", Required: false, Nullable: true}) {
		t.Fatalf("slice.kind fields[0] = %+v, want value array not-required nullable", stored.Fields[0])
	}
}

func TestShouldMarkMapFieldNullableAndNotRequiredWhenFieldIsMap_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "map.kind", Version: 1, Prototype: struct {
			Value map[string]int `json:"value"`
		}{}},
	})
	stored := findStoredContractForTest(t, contractSet, "map.kind")
	if len(stored.Fields) != 1 {
		t.Fatalf("map.kind field count = %d, want 1", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "value", Category: "object", Required: false, Nullable: true}) {
		t.Fatalf("map.kind fields[0] = %+v, want value object not-required nullable", stored.Fields[0])
	}
}

func TestShouldMarkInterfaceFieldNullableAndNotRequiredWhenFieldIsInterface_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "interface.kind", Version: 1, Prototype: struct {
			Value any `json:"value"`
		}{}},
	})
	stored := findStoredContractForTest(t, contractSet, "interface.kind")
	if len(stored.Fields) != 1 {
		t.Fatalf("interface.kind field count = %d, want 1", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "value", Category: "any", Required: false, Nullable: true}) {
		t.Fatalf("interface.kind fields[0] = %+v, want value any not-required nullable", stored.Fields[0])
	}
}

func TestShouldCategorizeByteSliceAsStringWhenFieldIsBytes_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "bytes.kind", Version: 1, Prototype: byteSliceContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "bytes.kind")
	if len(stored.Fields) != 1 {
		t.Fatalf("bytes.kind field count = %d, want 1", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "value", Category: "string", Required: false, Nullable: true}) {
		t.Fatalf("bytes.kind fields[0] = %+v, want value string not-required nullable", stored.Fields[0])
	}
}

func TestShouldCategorizeTimeFieldAsStringWhenFieldIsTime_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "time.kind", Version: 1, Prototype: timeFieldContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "time.kind")
	if len(stored.Fields) != 1 {
		t.Fatalf("time.kind field count = %d, want 1", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "value", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("time.kind fields[0] = %+v, want value string required non-nullable", stored.Fields[0])
	}
}

func TestShouldCategorizeRawMessageAsAnyWhenFieldIsRawMessage_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "raw.kind", Version: 1, Prototype: rawMessageContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "raw.kind")
	if len(stored.Fields) != 1 {
		t.Fatalf("raw.kind field count = %d, want 1", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "value", Category: "any", Required: true, Nullable: true}) {
		t.Fatalf("raw.kind fields[0] = %+v, want value any required nullable", stored.Fields[0])
	}
}

func TestShouldFlattenPointerEmbeddedStructWhenDerivingMetadata_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "pointer.embedded.kind", Version: 1, Prototype: pointerEmbeddedOuterContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "pointer.embedded.kind")
	if len(stored.Fields) != 2 {
		t.Fatalf("pointer.embedded.kind field count = %d, want 2", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "inner", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("pointer.embedded.kind fields[0] = %+v, want inner string required non-nullable", stored.Fields[0])
	}
	if stored.Fields[1] != (storedField{Name: "outer", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("pointer.embedded.kind fields[1] = %+v, want outer string required non-nullable", stored.Fields[1])
	}
}

func TestShouldNotFlattenEmbeddedStructWhenExplicitJSONNameGiven_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "explicit.embedded.kind", Version: 1, Prototype: explicitEmbeddedContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "explicit.embedded.kind")
	if len(stored.Fields) != 2 {
		t.Fatalf("explicit.embedded.kind field count = %d, want 2", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "inner", Category: "object", Required: true, Nullable: false}) {
		t.Fatalf("explicit.embedded.kind fields[0] = %+v, want inner object required non-nullable", stored.Fields[0])
	}
	if stored.Fields[1] != (storedField{Name: "outer", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("explicit.embedded.kind fields[1] = %+v, want outer string required non-nullable", stored.Fields[1])
	}
}

func TestShouldAcceptEmptyStructPrototypeWhenDerivingMetadata_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "empty.kind", Version: 1, Prototype: emptyPrototypeContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "empty.kind")
	if stored.Fields == nil {
		t.Fatal("empty.kind fields = nil, want empty non-nil slice")
	}
	if len(stored.Fields) != 0 {
		t.Fatalf("empty.kind field count = %d, want 0", len(stored.Fields))
	}
	if len(stored.Hash) != 64 {
		t.Fatalf("empty.kind hash length = %d, want 64", len(stored.Hash))
	}
}

func TestShouldMatchHashWhenPrototypeIsPointerToStruct_FR005(t *testing.T) {
	valueSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "pointer.prototype.kind", Version: 1, Prototype: simpleContractPayload{}},
	})
	pointerSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "pointer.prototype.kind", Version: 1, Prototype: &simpleContractPayload{}},
	})
	valueHash := findStoredContractForTest(t, valueSet, "pointer.prototype.kind").Hash
	pointerHash := findStoredContractForTest(t, pointerSet, "pointer.prototype.kind").Hash
	if valueHash != pointerHash {
		t.Fatalf("value hash %q != pointer hash %q, want equal", valueHash, pointerHash)
	}
}

func TestShouldFailOpenWhenDeclaredContractNameIsEmpty_FR002(t *testing.T) {
	store, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "", Version: 1, Prototype: simpleContractPayload{}},
	}})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "contract name must not be empty") {
		t.Fatalf("OpenMemory empty contract name error = %v, want contract name must not be empty", err)
	}
	if store != nil {
		t.Fatalf("OpenMemory store = %+v, want nil", store)
	}
}

func TestShouldFailOpenWhenDuplicateContractsDeclared_FR002(t *testing.T) {
	store, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "duplicate.kind", Version: 1, Prototype: simpleContractPayload{}},
		{Name: "duplicate.kind", Version: 1, Prototype: simpleContractPayload{}},
	}})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `contract "duplicate.kind" is declared more than once`) {
		t.Fatalf("OpenMemory duplicate contract error = %v, want declared more than once", err)
	}
	if store != nil {
		t.Fatalf("OpenMemory store = %+v, want nil", store)
	}
}

func TestShouldFailOpenWhenReservedContractDeclared_FR002(t *testing.T) {
	store, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "kv.set", Version: 1, Prototype: simpleContractPayload{}},
	}})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `contract "kv.set" is reserved for a builtin kind`) {
		t.Fatalf("OpenMemory reserved contract error = %v, want reserved builtin", err)
	}
	if store != nil {
		t.Fatalf("OpenMemory store = %+v, want nil", store)
	}
}

func TestShouldCreateNoStoreWhenDurableOpenRejectsEmptyContractName_FR002(t *testing.T) {
	storeDir := filepath.Join(t.TempDir(), "store")
	store, err := Open(storeDir, &Options{Contracts: []Contract{
		{Name: "", Version: 1, Prototype: simpleContractPayload{}},
	}})
	if err == nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "contract name must not be empty") {
		t.Fatalf("Open empty contract name error = %v, want contract name must not be empty", err)
	}
	if store != nil {
		t.Fatalf("Open store = %+v, want nil", store)
	}
	if _, statErr := os.Stat(storeDir); !os.IsNotExist(statErr) {
		t.Fatalf("store dir stat error = %v, want not exist", statErr)
	}
}
