package dsess

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

type pinnedContractPayload struct {
	Title string `json:"title"`
	Count int    `json:"count"`
}

type simpleContractPayload struct {
	Text string `json:"text"`
}

type orderedFieldsPayload struct {
	Zebra string `json:"zebra"`
	Alpha string `json:"alpha"`
}

type categorizedContractPayload struct {
	String string         `json:"string"`
	Number float64        `json:"number"`
	Bool   bool           `json:"bool"`
	Object map[string]int `json:"object"`
	Array  []string       `json:"array"`
	Any    any            `json:"any"`
}

type embeddedInnerContractPayload struct {
	Inner string `json:"inner"`
}

type embeddedOuterContractPayload struct {
	embeddedInnerContractPayload
	Outer string `json:"outer"`
}

type dashTaggedContractPayload struct {
	Visible string `json:"visible"`
	Secret  string `json:"-"`
}

type unexportedFieldContractPayload struct {
	Visible string `json:"visible"`
	hidden  string
}

type countValueContractPayload struct {
	Value int `json:"value"`
}

type textValueContractPayload struct {
	Value string `json:"value"`
}

func canonicalizeContractsForTest(t *testing.T, declared []Contract) canonicalContractSet {
	t.Helper()
	contractSet, err := canonicalizeContracts(declared)
	if err != nil {
		t.Fatalf("canonicalizeContracts: %v", err)
	}
	return contractSet
}

func mustCanonicalizeBuiltinSetForTest(t *testing.T) canonicalContractSet {
	t.Helper()
	return canonicalizeContractsForTest(t, nil)
}

func findStoredContractForTest(t *testing.T, contractSet canonicalContractSet, name string) storedContract {
	t.Helper()
	for _, stored := range contractSet.stored {
		if stored.Name == name {
			return stored
		}
	}
	t.Fatalf("stored contract %q missing from %v", name, contractSet.stored)
	return storedContract{}
}

func TestShouldSortContractsByKindNameWhenDeclarationOrderDiffers_FR001(t *testing.T) {
	declaredContracts := []Contract{
		{Name: "zeta.kind", Version: 1, Prototype: simpleContractPayload{}},
		{Name: "alpha.kind", Version: 1, Prototype: simpleContractPayload{}},
	}
	contractSet := canonicalizeContractsForTest(t, declaredContracts)
	if len(contractSet.stored) != 8 {
		t.Fatalf("stored contract count = %d, want 8", len(contractSet.stored))
	}
	if contractSet.stored[0].Name != "alpha.kind" {
		t.Fatalf("stored[0] name = %q, want alpha.kind", contractSet.stored[0].Name)
	}
	if contractSet.stored[1].Name != "consume" {
		t.Fatalf("stored[1] name = %q, want consume", contractSet.stored[1].Name)
	}
	if contractSet.stored[2].Name != "fork" {
		t.Fatalf("stored[2] name = %q, want fork", contractSet.stored[2].Name)
	}
	if contractSet.stored[3].Name != "genesis" {
		t.Fatalf("stored[3] name = %q, want genesis", contractSet.stored[3].Name)
	}
	if contractSet.stored[4].Name != "kv.delete" {
		t.Fatalf("stored[4] name = %q, want kv.delete", contractSet.stored[4].Name)
	}
	if contractSet.stored[5].Name != "kv.set" {
		t.Fatalf("stored[5] name = %q, want kv.set", contractSet.stored[5].Name)
	}
	if contractSet.stored[6].Name != "position" {
		t.Fatalf("stored[6] name = %q, want position", contractSet.stored[6].Name)
	}
	if contractSet.stored[7].Name != "zeta.kind" {
		t.Fatalf("stored[7] name = %q, want zeta.kind", contractSet.stored[7].Name)
	}
}

func TestShouldKeepContractHashStableWhenDeclarationOrderDiffers_FR001(t *testing.T) {
	alphaContract := Contract{Name: "alpha.kind", Version: 1, Prototype: simpleContractPayload{}}
	zetaContract := Contract{Name: "zeta.kind", Version: 1, Prototype: simpleContractPayload{}}
	firstSet := canonicalizeContractsForTest(t, []Contract{alphaContract, zetaContract})
	secondSet := canonicalizeContractsForTest(t, []Contract{zetaContract, alphaContract})
	firstAlpha := findStoredContractForTest(t, firstSet, "alpha.kind")
	secondAlpha := findStoredContractForTest(t, secondSet, "alpha.kind")
	if firstAlpha.Hash != secondAlpha.Hash {
		t.Fatalf("alpha hash across declaration orders = %q and %q, want equal", firstAlpha.Hash, secondAlpha.Hash)
	}
	firstZeta := findStoredContractForTest(t, firstSet, "zeta.kind")
	secondZeta := findStoredContractForTest(t, secondSet, "zeta.kind")
	if firstZeta.Hash != secondZeta.Hash {
		t.Fatalf("zeta hash across declaration orders = %q and %q, want equal", firstZeta.Hash, secondZeta.Hash)
	}
}

func TestShouldMatchPinnedContractHashWhenPrototypeIsFixed_FR001(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "pinned.kind", Version: 1, Prototype: pinnedContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "pinned.kind")
	const pinnedHashLiteral = "af366f055874a1eb2ce6b39e8e360873b420c23125642e004f5c0432fcd73c22"
	if stored.Hash != pinnedHashLiteral {
		t.Fatalf("pinned.kind hash = %q, want pinned %q", stored.Hash, pinnedHashLiteral)
	}
	if stored.Version != 1 {
		t.Fatalf("pinned.kind version = %d, want 1", stored.Version)
	}
	if len(stored.Fields) != 2 {
		t.Fatalf("pinned.kind field count = %d, want 2", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "count", Category: "number", Required: true, Nullable: false}) {
		t.Fatalf("pinned.kind fields[0] = %+v, want count number required non-nullable", stored.Fields[0])
	}
	if stored.Fields[1] != (storedField{Name: "title", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("pinned.kind fields[1] = %+v, want title string required non-nullable", stored.Fields[1])
	}
}

func TestShouldChangeContractHashWhenFieldTypeChanges_FR001(t *testing.T) {
	intSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "typed.kind", Version: 1, Prototype: countValueContractPayload{}},
	})
	textSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "typed.kind", Version: 1, Prototype: textValueContractPayload{}},
	})
	intHash := findStoredContractForTest(t, intSet, "typed.kind").Hash
	textHash := findStoredContractForTest(t, textSet, "typed.kind").Hash
	if intHash == textHash {
		t.Fatalf("field type change kept hash %q", intHash)
	}
}

func TestShouldChangeContractHashWhenVersionChanges_FR001(t *testing.T) {
	versionOneSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "versioned.kind", Version: 1, Prototype: simpleContractPayload{}},
	})
	versionTwoSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "versioned.kind", Version: 2, Prototype: simpleContractPayload{}},
	})
	versionOneHash := findStoredContractForTest(t, versionOneSet, "versioned.kind").Hash
	versionTwoHash := findStoredContractForTest(t, versionTwoSet, "versioned.kind").Hash
	if versionOneHash == versionTwoHash {
		t.Fatalf("version change kept hash %q", versionOneHash)
	}
}

func TestShouldFlattenEmbeddedStructFieldsWhenDerivingMetadata_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "embedded.kind", Version: 1, Prototype: embeddedOuterContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "embedded.kind")
	if len(stored.Fields) != 2 {
		t.Fatalf("embedded.kind field count = %d, want 2", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "inner", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("embedded.kind fields[0] = %+v, want inner string required non-nullable", stored.Fields[0])
	}
	if stored.Fields[1] != (storedField{Name: "outer", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("embedded.kind fields[1] = %+v, want outer string required non-nullable", stored.Fields[1])
	}
}

func TestShouldSkipDashTaggedFieldWhenDerivingMetadata_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "dash.kind", Version: 1, Prototype: dashTaggedContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "dash.kind")
	if len(stored.Fields) != 1 {
		t.Fatalf("dash.kind field count = %d, want 1", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "visible", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("dash.kind fields[0] = %+v, want visible string required non-nullable", stored.Fields[0])
	}
}

func TestShouldSkipUnexportedFieldWhenDerivingMetadata_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "unexported.kind", Version: 1, Prototype: unexportedFieldContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "unexported.kind")
	if len(stored.Fields) != 1 {
		t.Fatalf("unexported.kind field count = %d, want 1", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "visible", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("unexported.kind fields[0] = %+v, want visible string required non-nullable", stored.Fields[0])
	}
}

func TestShouldSortFieldsByJSONNameWhenPrototypeDeclaresReverseOrder_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "ordered.kind", Version: 1, Prototype: orderedFieldsPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "ordered.kind")
	if len(stored.Fields) != 2 {
		t.Fatalf("ordered.kind field count = %d, want 2", len(stored.Fields))
	}
	if stored.Fields[0].Name != "alpha" {
		t.Fatalf("ordered.kind fields[0] name = %q, want alpha", stored.Fields[0].Name)
	}
	if stored.Fields[1].Name != "zebra" {
		t.Fatalf("ordered.kind fields[1] name = %q, want zebra", stored.Fields[1].Name)
	}
}

func TestShouldCategorizeFieldKindsWhenDerivingMetadata_FR005(t *testing.T) {
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "categorized.kind", Version: 1, Prototype: categorizedContractPayload{}},
	})
	stored := findStoredContractForTest(t, contractSet, "categorized.kind")
	if len(stored.Fields) != 6 {
		t.Fatalf("categorized.kind field count = %d, want 6", len(stored.Fields))
	}
	if stored.Fields[0] != (storedField{Name: "any", Category: "any", Required: false, Nullable: true}) {
		t.Fatalf("categorized.kind fields[0] = %+v, want any any not-required nullable", stored.Fields[0])
	}
	if stored.Fields[1] != (storedField{Name: "array", Category: "array", Required: false, Nullable: true}) {
		t.Fatalf("categorized.kind fields[1] = %+v, want array array not-required nullable", stored.Fields[1])
	}
	if stored.Fields[2] != (storedField{Name: "bool", Category: "bool", Required: true, Nullable: false}) {
		t.Fatalf("categorized.kind fields[2] = %+v, want bool bool required non-nullable", stored.Fields[2])
	}
	if stored.Fields[3] != (storedField{Name: "number", Category: "number", Required: true, Nullable: false}) {
		t.Fatalf("categorized.kind fields[3] = %+v, want number number required non-nullable", stored.Fields[3])
	}
	if stored.Fields[4] != (storedField{Name: "object", Category: "object", Required: false, Nullable: true}) {
		t.Fatalf("categorized.kind fields[4] = %+v, want object object not-required nullable", stored.Fields[4])
	}
	if stored.Fields[5] != (storedField{Name: "string", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("categorized.kind fields[5] = %+v, want string string required non-nullable", stored.Fields[5])
	}
}

func TestShouldRecordBuiltinContractsWhenGenesisCreated_FR001(t *testing.T) {
	store, err := OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	genesisCell := store.byID[store.leaf]
	var payload genesisPayload
	if err := json.Unmarshal(genesisCell.Payload, &payload); err != nil {
		t.Fatalf("unmarshal genesis payload: %v", err)
	}
	if payload.Format != 4 {
		t.Fatalf("genesis format = %d, want 4", payload.Format)
	}
	if len(payload.Contracts) != 6 {
		t.Fatalf("genesis contract count = %d, want 6", len(payload.Contracts))
	}
	if payload.Contracts[0].Name != "consume" {
		t.Fatalf("genesis contracts[0] name = %q, want consume", payload.Contracts[0].Name)
	}
	if payload.Contracts[1].Name != "fork" {
		t.Fatalf("genesis contracts[1] name = %q, want fork", payload.Contracts[1].Name)
	}
	if payload.Contracts[2].Name != "genesis" {
		t.Fatalf("genesis contracts[2] name = %q, want genesis", payload.Contracts[2].Name)
	}
	if payload.Contracts[3].Name != "kv.delete" {
		t.Fatalf("genesis contracts[3] name = %q, want kv.delete", payload.Contracts[3].Name)
	}
	if payload.Contracts[4].Name != "kv.set" {
		t.Fatalf("genesis contracts[4] name = %q, want kv.set", payload.Contracts[4].Name)
	}
	if payload.Contracts[5].Name != "position" {
		t.Fatalf("genesis contracts[5] name = %q, want position", payload.Contracts[5].Name)
	}
	consumeContract := payload.Contracts[0]
	if consumeContract.Version != 1 {
		t.Fatalf("consume version = %d, want 1", consumeContract.Version)
	}
	if len(consumeContract.Fields) != 1 {
		t.Fatalf("consume field count = %d, want 1", len(consumeContract.Fields))
	}
	if consumeContract.Fields[0] != (storedField{Name: "ref", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("consume fields[0] = %+v, want ref string required non-nullable", consumeContract.Fields[0])
	}
	genesisContract := payload.Contracts[2]
	if len(genesisContract.Fields) != 6 {
		t.Fatalf("genesis contract field count = %d, want 6", len(genesisContract.Fields))
	}
	if genesisContract.Fields[0] != (storedField{Name: "contracts", Category: "array", Required: false, Nullable: true}) {
		t.Fatalf("genesis contract fields[0] = %+v, want contracts array not-required nullable", genesisContract.Fields[0])
	}
	if genesisContract.Fields[1] != (storedField{Name: "disableHash", Category: "bool", Required: false, Nullable: false}) {
		t.Fatalf("genesis contract fields[1] = %+v, want disableHash bool not-required non-nullable", genesisContract.Fields[1])
	}
	if genesisContract.Fields[2] != (storedField{Name: "format", Category: "number", Required: true, Nullable: false}) {
		t.Fatalf("genesis contract fields[2] = %+v, want format number required non-nullable", genesisContract.Fields[2])
	}
	if genesisContract.Fields[3] != (storedField{Name: "maxPayloadBytes", Category: "number", Required: true, Nullable: false}) {
		t.Fatalf("genesis contract fields[3] = %+v, want maxPayloadBytes number required non-nullable", genesisContract.Fields[3])
	}
	kvSetContract := payload.Contracts[4]
	if len(kvSetContract.Fields) != 2 {
		t.Fatalf("kv.set field count = %d, want 2", len(kvSetContract.Fields))
	}
	if kvSetContract.Fields[0] != (storedField{Name: "key", Category: "string", Required: true, Nullable: false}) {
		t.Fatalf("kv.set fields[0] = %+v, want key string required non-nullable", kvSetContract.Fields[0])
	}
	if kvSetContract.Fields[1] != (storedField{Name: "value", Category: "any", Required: true, Nullable: true}) {
		t.Fatalf("kv.set fields[1] = %+v, want value any required nullable", kvSetContract.Fields[1])
	}
}

func TestShouldRecordDeclaredContractWhenGenesisCreated_FR001(t *testing.T) {
	store, err := OpenMemory(&Options{Contracts: []Contract{
		{Name: "pinned.kind", Version: 1, Prototype: pinnedContractPayload{}},
	}})
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer store.Close()
	genesisCell := store.byID[store.leaf]
	var payload genesisPayload
	if err := json.Unmarshal(genesisCell.Payload, &payload); err != nil {
		t.Fatalf("unmarshal genesis payload: %v", err)
	}
	if len(payload.Contracts) != 7 {
		t.Fatalf("genesis contract count = %d, want 7", len(payload.Contracts))
	}
	if payload.Contracts[5].Name != "pinned.kind" {
		t.Fatalf("genesis contracts[5] name = %q, want pinned.kind", payload.Contracts[5].Name)
	}
	if payload.Contracts[5].Hash != "af366f055874a1eb2ce6b39e8e360873b420c23125642e004f5c0432fcd73c22" {
		t.Fatalf("genesis pinned.kind hash = %q, want pinned hash literal", payload.Contracts[5].Hash)
	}
	if payload.Contracts[6].Name != "position" {
		t.Fatalf("genesis contracts[6] name = %q, want position", payload.Contracts[6].Name)
	}
}

func TestShouldStorePrototypeTypeAndVerifierWhenContractCanonicalized_FR002(t *testing.T) {
	verifyPinned := func(cell *Cell) error {
		return errors.New("pinned rejected")
	}
	contractSet := canonicalizeContractsForTest(t, []Contract{
		{Name: "pinned.kind", Version: 1, Prototype: pinnedContractPayload{}, Verify: verifyPinned},
	})
	runtimeContract, exists := contractSet.runtime["pinned.kind"]
	if !exists {
		t.Fatalf("runtime contract pinned.kind missing from %v", contractSet.runtime)
	}
	if runtimeContract.prototypeType != reflect.TypeOf(pinnedContractPayload{}) {
		t.Fatalf("pinned.kind prototype type = %v, want pinnedContractPayload", runtimeContract.prototypeType)
	}
	if runtimeContract.verify == nil {
		t.Fatal("pinned.kind verifier = nil, want pinned rejected verifier")
	}
	verifyErr := runtimeContract.verify(&Cell{})
	if verifyErr == nil || verifyErr.Error() != "pinned rejected" {
		t.Fatalf("pinned.kind verifier error = %v, want pinned rejected", verifyErr)
	}
	builtinRuntime, builtinExists := contractSet.runtime["kv.set"]
	if !builtinExists {
		t.Fatal("runtime contract kv.set missing")
	}
	if builtinRuntime.prototypeType != reflect.TypeOf(kvSetPayload{}) {
		t.Fatalf("kv.set prototype type = %v, want kvSetPayload", builtinRuntime.prototypeType)
	}
	if builtinRuntime.verify != nil {
		t.Fatal("kv.set verifier non-nil, want nil")
	}
}
