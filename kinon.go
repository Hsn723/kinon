// Package kinon marshals and unmarshals kintone REST API records
// to and from plain Go structs.
//
// kintone represents a record as {"<FIELD_CODE>": {"type": "<KINTONE_FIELD_TYPE>", "value": <VALUE>}, ...}
//
// This package removes that envelope: tag struct fields with their field code and value
// are decoded straight into the Go type.
//
//	type Patient struct {
//	   ID   int   `kinon:"$id"`
//	   Name string `kinon:"名前"`
//	   Age  int   `kinon:"年齢"`
//	}
//
// Tag syntax: kinon:"<field code>[.option...]"
//
// Options:
//
// type=<KINTONE_FIELD_TYPE>   kintone field type. Read-only types in kintone automatically imply "readonly".
// omitempty                   Skip the field when marshaling if it is empty.
// readonly                    Skip the field if ForWrite mode.
// rowid                       (subtable row structs only) Receives the subtable row's "id".
package kinon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

// Encoder holds (un)marshaling options.
type Encoder struct {
	// DisallowUnknownFields makes Unmarshal fail when the record contains a field code
	// but no struct field is tagged with that code.
	DisallowUnknownFields bool

	// ForWrite makes Marshal produce a payload suitable for Add/Update operations
	// by omitting fields for which kintone does not allow writing.
	ForWrite bool
}

var defaultEncoder Encoder

// Unmarshal decodes a kintone record into the given struct.
//
//   - v is *struct: one record. Accepts the record object itself of a {"record": {...}} response; the "record" wrapper is unwrapped automatically.
//   - v is *[]struct or 8[]*struct: multiple records. Accepts the "records" array of a {"records": [...]} response; the "records" wrapper is unwrapped automatically. Other top-level keys (totalCount, ...) are ignored.
func Unmarshal(data []byte, v any) error { return defaultEncoder.Unmarshal(data, v) }

// Marshal encodes v as a kintone record object.
func Marshal(v any) ([]byte, error) { return defaultEncoder.Marshal(v) }

// MarshalForWrite encodes v for use with Add/Update operations, omitting read-only fields.
func MarshalForWrite(v any) ([]byte, error) { return Encoder{ForWrite: true}.Marshal(v) }

func (e Encoder) Unmarshal(data []byte, v any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("kinon: target must be a non-nil pointer, got %T", v)
	}
	switch rv.Elem().Kind() {
	case reflect.Struct:
		return e.unmarshal(data, rv.Elem())
	case reflect.Slice:
		return e.unmarshalSlice(data, rv.Elem())
	}
	return fmt.Errorf("kinon: target must point to a struct or slice of structs, got %T", v)
}

func (e Encoder) Marshal(v any) ([]byte, error) {
	rv := reflect.ValueOf(v)
	for rv.IsValid() && (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) {
		if rv.IsNil() {
			return nil, errors.New("kinon: cannot marshal nil value")
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() || rv.Kind() != reflect.Struct {
		return nil, fmt.Errorf("kinon: Marshal requires a struct or pointer to struct, got %T", v)
	}
	rec, err := e.encodeRecord(rv)
	if err != nil {
		return nil, err
	}
	return marshalNoEscape(rec)
}

func (e Encoder) unmarshal(data []byte, rv reflect.Value) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	return e.decodeRecord(unwrapRecord(raw), rv)
}

func (e Encoder) unmarshalSlice(data []byte, rv reflect.Value) error {
	var recs []map[string]json.RawMessage
	if t := bytes.TrimSpace(data); len(t) > 0 && t[0] == '[' {
		if err := json.Unmarshal(data, &recs); err != nil {
			return err
		}
	} else {
		var resp struct {
			Records []map[string]json.RawMessage `json:"records"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return err
		}
		recs = resp.Records
	}

	st := rv.Type()
	elemT := st.Elem()
	isPtr := elemT.Kind() == reflect.Pointer
	base := elemT
	if isPtr {
		base = elemT.Elem()
	}
	if base.Kind() != reflect.Struct {
		return fmt.Errorf("kinon: slice element must be a struct or *struct, got %s", elemT)
	}
	out := reflect.MakeSlice(st, len(recs), len(recs))
	for i, rec := range recs {
		var target reflect.Value
		if isPtr {
			nv := reflect.New(base)
			out.Index(i).Set(nv)
			target = nv.Elem()
		} else {
			target = out.Index(i)
		}
		if err := e.decodeRecord(rec, target); err != nil {
			return wrapField(fmt.Sprintf("records[%d]", i), err)
		}
	}
	rv.Set(out)
	return nil
}

func unwrapRecord(raw map[string]json.RawMessage) map[string]json.RawMessage {
	inner, ok := raw["record"]
	if !ok || len(raw) != 1 {
		return raw
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(inner, &m) != nil || m == nil {
		return raw
	}
	if isFieldObject(m) {
		return raw
	}
	return m
}

func isFieldObject(m map[string]json.RawMessage) bool {
	kt, hasType := m["type"]
	_, hasValue := m["value"]
	if !hasType || !hasValue {
		return false
	}
	kt = bytes.TrimSpace(kt)
	return len(kt) > 0 && kt[0] == '"'
}

func marshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
