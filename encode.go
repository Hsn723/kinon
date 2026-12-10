package kinon

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"
)

type cell struct {
	Type  string          `json:"type,omitempty"`
	Value json.RawMessage `json:"value"`
}

func (e Encoder) encodeRecord(rv reflect.Value) (map[string]cell, error) {
	si, err := structInfoFor(rv.Type())
	if err != nil {
		return nil, err
	}
	rec := make(map[string]cell, len(si.fields))
	for _, fi := range si.fields {
		if e.ForWrite && fi.readOnly {
			continue
		}
		fv := rv.FieldByIndex(fi.index)
		if fi.omitEmpty && isEmptyValue(fv) {
			continue
		}
		val, err := e.encodeValue(fv, fi.kintoneType)
		if err != nil {
			return nil, wrapField(fi.code, err)
		}
		kt := fi.kintoneType
		if kt == "" && isSubtableType(fv.Type()) {
			kt = "SUBTABLE"
		}
		rec[fi.code] = cell{Type: kt, Value: val}
	}
	return rec, nil
}

func (e Encoder) encodeValuePtr(v reflect.Value, t reflect.Type, kt string) (json.RawMessage, error) {
	if v.IsNil() {
		if t.Elem().Kind() == reflect.Slice {
			return json.RawMessage("[]"), nil
		}
		return json.RawMessage("null"), nil
	}
	return e.encodeValue(v.Elem(), kt)
}

func (e Encoder) encodeValue(v reflect.Value, kt string) (json.RawMessage, error) {
	t := v.Type()

	if t.Kind() == reflect.Pointer {
		return e.encodeValuePtr(v, t, kt)
	}

	rowT, isPtr, isTable, err := subtableElem(t)
	if err != nil {
		return nil, err
	}
	if isTable {
		return e.encodeSubtable(v, rowT, isPtr)
	}

	switch {
	case t == timeType:
		return encodeTime(v.Interface().(time.Time), kt)
	case t == jsonNumberType:
		b, err := marshalNoEscape(v.String())
		return json.RawMessage(b), err
	case isNumberKind(t.Kind()) && !hasMarshaler(t):
		s, err := formatNumber(v)
		if err != nil {
			return nil, err
		}
		b, err := marshalNoEscape(s)
		return json.RawMessage(b), err
	case t.Kind() == reflect.Slice && v.IsNil() && t != rawMessageType:
		// kintone array fields want [] rather than null.
		return json.RawMessage("[]"), nil
	}

	b, err := marshalNoEscape(v.Interface())
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

func (e Encoder) encodeSubtable(v reflect.Value, rowT reflect.Type, isPtr bool) (json.RawMessage, error) {
	if v.IsNil() {
		return json.RawMessage("[]"), nil
	}
	si, err := structInfoFor(rowT)
	if err != nil {
		return nil, err
	}
	type row struct {
		ID    string          `json:"id,omitempty"`
		Value map[string]cell `json:"value"`
	}
	rows := make([]row, 0, v.Len())
	for i := 0; i < v.Len(); i++ {
		rv := v.Index(i)
		if isPtr {
			if rv.IsNil() {
				return nil, wrapField(fmt.Sprintf("[%d]", i), fmt.Errorf("nil row"))
			}
			rv = rv.Elem()
		}
		rec, err := e.encodeRecord(rv)
		if err != nil {
			return nil, wrapField(fmt.Sprintf("[%d]", i), err)
		}
		r := row{Value: rec}
		if si.rowID != nil {
			r.ID = rowIDString(rv.FieldByIndex(si.rowID.index))
		}
		rows = append(rows, r)
	}
	b, err := marshalNoEscape(rows)
	return json.RawMessage(b), err
}

func encodeTime(t time.Time, kt string) (json.RawMessage, error) {
	if t.IsZero() {
		return json.RawMessage("null"), nil
	}
	var s string
	switch kt {
	case "DATE":
		s = t.Format(dateLayout)
	case "TIME":
		s = t.Format(timeLayout)
	default:
		s = t.Format(time.RFC3339)
	}
	b, err := marshalNoEscape(s)
	return json.RawMessage(b), err
}
