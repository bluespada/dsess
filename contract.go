package dsess

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"lukechampine.com/blake3"
)

// Contract declares one kind accepted by a DB opened with Options.Contracts. Prototype holds a struct value or a pointer to a struct whose exported JSON fields derive the contract field metadata. Verify runs on appended candidate cells of the kind, and a nil Verify accepts every candidate cell.
type Contract struct {
	Name      string
	Version   int
	Prototype any
	Verify    VerifyFunc
}

type storedContract struct {
	Name    string        `json:"name"`
	Version int           `json:"version"`
	Fields  []storedField `json:"fields"`
	Hash    string        `json:"hash"`
}

type storedField struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Required bool   `json:"required"`
	Nullable bool   `json:"nullable"`
}

type runtimeContract struct {
	stored        storedContract
	prototypeType reflect.Type
	verify        VerifyFunc
}

type canonicalContractSet struct {
	stored  []storedContract
	runtime map[string]runtimeContract
}

type consumePayload struct {
	Ref string `json:"ref"`
}

const contractHashContext = "github.com/bluespada/dsess 2026-12-10 contract hash v2"

var (
	rawMessageType = reflect.TypeOf(json.RawMessage{})
	timeType       = reflect.TypeOf(time.Time{})
)

func canonicalizeContracts(declared []Contract) (canonicalContractSet, error) {
	builtinContracts := buildBuiltinContracts()
	reservedNames := make(map[string]bool, len(builtinContracts))
	for _, builtinContract := range builtinContracts {
		reservedNames[builtinContract.Name] = true
	}
	seenNames := make(map[string]bool, len(declared))
	for _, declaredContract := range declared {
		if declaredContract.Name == "" {
			return canonicalContractSet{}, fmt.Errorf("%w: contract name must not be empty", ErrInvalidInput)
		}
		if declaredContract.Version < 1 {
			return canonicalContractSet{}, fmt.Errorf("%w: contract %q version must be at least 1: %d", ErrInvalidInput, declaredContract.Name, declaredContract.Version)
		}
		if reservedNames[declaredContract.Name] {
			return canonicalContractSet{}, fmt.Errorf("%w: contract %q is reserved for a builtin kind", ErrInvalidInput, declaredContract.Name)
		}
		if seenNames[declaredContract.Name] {
			return canonicalContractSet{}, fmt.Errorf("%w: contract %q is declared more than once", ErrInvalidInput, declaredContract.Name)
		}
		seenNames[declaredContract.Name] = true
	}
	combinedContracts := make([]Contract, 0, len(builtinContracts)+len(declared))
	combinedContracts = append(combinedContracts, builtinContracts...)
	combinedContracts = append(combinedContracts, declared...)
	storedContracts := make([]storedContract, 0, len(combinedContracts))
	runtimeContracts := make(map[string]runtimeContract, len(combinedContracts))
	for _, combinedContract := range combinedContracts {
		fields, prototypeType, err := deriveStoredFields(combinedContract.Prototype)
		if err != nil {
			return canonicalContractSet{}, fmt.Errorf("%w: contract %q: %w", ErrInvalidInput, combinedContract.Name, err)
		}
		stored := storedContract{
			Name:    combinedContract.Name,
			Version: combinedContract.Version,
			Fields:  fields,
		}
		stored.Hash = computeContractHash(stored)
		storedContracts = append(storedContracts, stored)
		runtimeContracts[combinedContract.Name] = runtimeContract{
			stored:        stored,
			prototypeType: prototypeType,
			verify:        combinedContract.Verify,
		}
	}
	sort.Slice(storedContracts, func(firstIndex int, secondIndex int) bool {
		return storedContracts[firstIndex].Name < storedContracts[secondIndex].Name
	})
	return canonicalContractSet{stored: storedContracts, runtime: runtimeContracts}, nil
}

func buildBuiltinContracts() []Contract {
	return []Contract{
		{Name: genesisKind, Version: 1, Prototype: genesisPayload{}},
		{Name: kvSetKind, Version: 1, Prototype: kvSetPayload{}},
		{Name: kvDeleteKind, Version: 1, Prototype: kvDeletePayload{}},
		{Name: positionKind, Version: 1, Prototype: positionPayload{}},
		{Name: consumeKind, Version: 1, Prototype: consumePayload{}},
		{Name: forkKind, Version: 1, Prototype: forkPayload{}},
	}
}

func deriveStoredFields(prototype any) ([]storedField, reflect.Type, error) {
	if prototype == nil {
		return nil, nil, fmt.Errorf("%w: prototype must not be nil", ErrInvalidInput)
	}
	prototypeType := reflect.TypeOf(prototype)
	structType := prototypeType
	if structType.Kind() == reflect.Pointer {
		structType = structType.Elem()
	}
	if structType.Kind() != reflect.Struct {
		return nil, nil, fmt.Errorf("%w: prototype must be a struct, got %s", ErrInvalidInput, prototypeType.String())
	}
	collectedFields := make(map[string]storedField)
	if err := collectStructFields(structType, collectedFields, map[reflect.Type]bool{structType: true}); err != nil {
		return nil, nil, err
	}
	fields := make([]storedField, 0, len(collectedFields))
	for _, field := range collectedFields {
		fields = append(fields, field)
	}
	sort.Slice(fields, func(firstIndex int, secondIndex int) bool {
		return fields[firstIndex].Name < fields[secondIndex].Name
	})
	return fields, structType, nil
}

func collectStructFields(structType reflect.Type, collectedFields map[string]storedField, visitingTypes map[reflect.Type]bool) error {
	for fieldIndex := 0; fieldIndex < structType.NumField(); fieldIndex++ {
		structField := structType.Field(fieldIndex)
		jsonName, omitEmpty, skipField := parseFieldJSONTag(structField)
		if skipField {
			continue
		}
		if structField.Anonymous && jsonName == "" {
			embeddedType := structField.Type
			if embeddedType.Kind() == reflect.Pointer {
				embeddedType = embeddedType.Elem()
			}
			if embeddedType.Kind() == reflect.Struct && embeddedType != timeType {
				if visitingTypes[embeddedType] {
					continue
				}
				visitingTypes[embeddedType] = true
				err := collectStructFields(embeddedType, collectedFields, visitingTypes)
				delete(visitingTypes, embeddedType)
				if err != nil {
					return err
				}
				continue
			}
		}
		if structField.PkgPath != "" && !(structField.Anonymous && jsonName != "") {
			continue
		}
		effectiveName := jsonName
		if effectiveName == "" {
			effectiveName = structField.Name
		}
		if _, exists := collectedFields[effectiveName]; exists {
			return fmt.Errorf("%w: duplicate JSON field name %q", ErrInvalidInput, effectiveName)
		}
		collectedFields[effectiveName] = classifyFieldType(effectiveName, structField.Type, omitEmpty)
	}
	return nil
}

func parseFieldJSONTag(structField reflect.StructField) (string, bool, bool) {
	tagValue, hasTag := structField.Tag.Lookup("json")
	if !hasTag {
		return "", false, false
	}
	if tagValue == "-" {
		return "", false, true
	}
	tagParts := strings.Split(tagValue, ",")
	omitEmpty := false
	for _, tagPart := range tagParts[1:] {
		if tagPart == "omitempty" {
			omitEmpty = true
		}
	}
	return tagParts[0], omitEmpty, false
}

func classifyFieldType(jsonName string, fieldType reflect.Type, omitEmpty bool) storedField {
	required := !omitEmpty
	nullable := false
	categoryType := fieldType
	for categoryType.Kind() == reflect.Pointer {
		nullable = true
		required = false
		categoryType = categoryType.Elem()
	}
	if categoryType == rawMessageType {
		return storedField{Name: jsonName, Category: "any", Required: required, Nullable: true}
	}
	if categoryType == timeType {
		return storedField{Name: jsonName, Category: "string", Required: required, Nullable: nullable}
	}
	category := "any"
	switch categoryType.Kind() {
	case reflect.String:
		category = "string"
	case reflect.Bool:
		category = "bool"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		category = "number"
	case reflect.Struct:
		category = "object"
	case reflect.Map:
		category = "object"
		nullable = true
		required = false
	case reflect.Slice:
		if categoryType.Elem().Kind() == reflect.Uint8 {
			category = "string"
		} else {
			category = "array"
		}
		nullable = true
		required = false
	case reflect.Array:
		category = "array"
	case reflect.Interface:
		category = "any"
		nullable = true
		required = false
	}
	return storedField{Name: jsonName, Category: category, Required: required, Nullable: nullable}
}

func computeContractHash(stored storedContract) string {
	hashInput := make([]byte, 0, 64)
	hashInput = writeLengthPrefixedField(hashInput, []byte(stored.Name))
	hashInput = writeLengthPrefixedField(hashInput, []byte(strconv.Itoa(stored.Version)))
	hashInput = writeLengthPrefixedField(hashInput, []byte(strconv.Itoa(len(stored.Fields))))
	for _, field := range stored.Fields {
		hashInput = writeLengthPrefixedField(hashInput, []byte(field.Name))
		hashInput = writeLengthPrefixedField(hashInput, []byte(field.Category))
		hashInput = writeLengthPrefixedField(hashInput, []byte(strconv.FormatBool(field.Required)))
		hashInput = writeLengthPrefixedField(hashInput, []byte(strconv.FormatBool(field.Nullable)))
	}
	var digest [32]byte
	blake3.DeriveKey(digest[:], contractHashContext, hashInput)
	return hex.EncodeToString(digest[:])
}

func validatePayloadAgainstContract(contract runtimeContract, payload json.RawMessage) error {
	kindName := contract.stored.Name
	var presentFields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &presentFields); err != nil {
		return fmt.Errorf("%w: kind %q payload must be a JSON object: %w", ErrInvalidInput, kindName, err)
	}
	if presentFields == nil {
		return fmt.Errorf("%w: kind %q payload must be a JSON object", ErrInvalidInput, kindName)
	}
	declaredFields := make(map[string]storedField, len(contract.stored.Fields))
	for _, storedFieldEntry := range contract.stored.Fields {
		declaredFields[storedFieldEntry.Name] = storedFieldEntry
	}
	presentFieldNames := make([]string, 0, len(presentFields))
	for presentFieldName := range presentFields {
		presentFieldNames = append(presentFieldNames, presentFieldName)
	}
	sort.Strings(presentFieldNames)
	for _, presentFieldName := range presentFieldNames {
		if _, declared := declaredFields[presentFieldName]; !declared {
			return fmt.Errorf("%w: kind %q payload has unknown field %q", ErrInvalidInput, kindName, presentFieldName)
		}
	}
	for _, storedFieldEntry := range contract.stored.Fields {
		rawFieldValue, present := presentFields[storedFieldEntry.Name]
		if !present {
			if storedFieldEntry.Required {
				return fmt.Errorf("%w: kind %q payload is missing required field %q", ErrInvalidInput, kindName, storedFieldEntry.Name)
			}
			continue
		}
		if !storedFieldEntry.Nullable && bytes.Equal(bytes.TrimSpace(rawFieldValue), []byte("null")) {
			return fmt.Errorf("%w: kind %q payload field %q must not be null", ErrInvalidInput, kindName, storedFieldEntry.Name)
		}
	}
	if contract.prototypeType == nil {
		return nil
	}
	prototypeInstance := reflect.New(contract.prototypeType)
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(prototypeInstance.Interface()); err != nil {
		return fmt.Errorf("%w: kind %q payload does not conform: %w", ErrInvalidInput, kindName, err)
	}
	var trailingValue json.RawMessage
	if err := decoder.Decode(&trailingValue); err != io.EOF {
		return fmt.Errorf("%w: kind %q payload has trailing data", ErrInvalidInput, kindName)
	}
	return nil
}
