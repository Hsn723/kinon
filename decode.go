package kinon

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (e Encoder) decodeRecord(raw map[string]json.RawMessage, rv reflect.Value) error {
	if rv.Kind() != reflect.Struct {
		return fmt.Errorf("kinon: canno decode a record into %s", rv.Type())
	}
	si, err := structInfoFor(rv.Type())
	if err != nil {
		return err
	}

	for _, fi := range si.fields {
		cRaw, ok := raw[fi.code]
		if !ok {
			continue
		}
		var val struct {
			Value json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal(cRaw, &val); err != nil {
			return wrapField(fi.code, err)
		}
		if err := e.decodeValue(val.Value, rv.FieldByIndex(fi.index)); err != nil {
			return wrapField(fi.code, err)
		}
	}

	if e.DisallowUnknownFields {
		var unknown []string
		for code := range raw {
			if _, ok := si.byCode[code]; !ok {
				unknown = append(unknown, code)
			}
		}
		if len(unknown) > 0 {
			sort.Strings(unknown)
			return &FieldError{
				Path: unknown[0],
				Err:  fmt.Errorf("no struct field  tagged with this field code"),
			}
		}
	}
	return nil
}

func (e Encoder) decodeValuePtr(raw json.RawMessage, dst reflect.Value, t reflect.Type) error {
	if isNull(raw) {
		dst.Set(reflect.Zero(t))
		return nil
	}
	et := t.Elem()
	// kintone uses "" for an empty number/date/etc. so we map that to nil.
	if isEmptyString(raw) && (isNumberKind(et.Kind()) || et == timeType || et == jsonNumberType || et.Kind() == reflect.Struct) {
		dst.Set(reflect.Zero(t))
		return nil
	}
	nv := reflect.New(et)
	if err := e.decodeValue(raw, nv.Elem()); err != nil {
		return err
	}
	dst.Set(nv)
	return nil
}

func (e Encoder) decodeValue(raw json.RawMessage, dst reflect.Value) error {
	t := dst.Type()
	if t.Kind() == reflect.Pointer {
		return e.decodeValuePtr(raw, dst, t)
	}

	rowT, isPtr, isTable, err := subtableElem(t)
	if err != nil {
		return err
	}
	if isTable {
		return e.decodeSubtable(raw, dst, rowT, isPtr)
	}

	switch {
	case t == timeType:
		return decodeTime(raw, dst)
	case t == jsonNumberType:
		return decodeJsonNumber(raw, dst)
	case isNumberKind(t.Kind()) && !hasUnmarshaler(t):
		return decodeNumber(raw, dst)
	}
	return decodeDelegate(raw, dst)
}

func (e Encoder) decodeSubtable(raw json.RawMessage, dst reflect.Value, rowT reflect.Type, isPtr bool) error {
	if isNull(raw) {
		dst.Set(reflect.Zero(dst.Type()))
		return nil
	}
	si, err := structInfoFor(rowT)
	if err != nil {
		return err
	}
	var rows []struct {
		ID    json.RawMessage            `json:"id"`
		Value map[string]json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return err
	}
	out := reflect.MakeSlice(dst.Type(), len(rows), len(rows))
	for i, row := range rows {
		var target reflect.Value
		if isPtr {
			nv := reflect.New(rowT)
			out.Index(i).Set(nv)
			target = nv.Elem()
		} else {
			target = out.Index(i)
		}
		if si.rowID != nil && !isNull(row.ID) {
			if err := e.decodeValue(row.ID, target.FieldByIndex(si.rowID.index)); err != nil {
				return wrapField(fmt.Sprintf("[%d]", i), err)
			}
		}
		if err := e.decodeRecord(row.Value, target); err != nil {
			return wrapField(fmt.Sprintf("[%d]", i), err)
		}
	}
	dst.Set(out)
	return nil
}

// decodeDelegate delegates decoding to encoding/json.
func decodeDelegate(raw json.RawMessage, dst reflect.Value) error {
	if len(raw) == 0 {
		return nil
	}
	if isEmptyString(raw) && dst.Kind() == reflect.Struct {
		raw = json.RawMessage("null")
	}
	return json.Unmarshal(raw, dst.Addr().Interface())
}

func decodeNumber(raw json.RawMessage, dst reflect.Value) error {
	s, err := scalarString(raw)
	if err != nil {
		return err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		dst.Set(reflect.Zero(dst.Type()))
		return nil
	}
	bits := dst.Type().Bits()
	switch dst.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(s, 10, bits)
		if err != nil {
			return fmt.Errorf("cannot use %q as %s: %w", s, dst.Type(), err)
		}
		dst.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(s, 10, bits)
		if err != nil {
			return fmt.Errorf("cannot use %q as %s: %w", s, dst.Type(), err)
		}
		dst.SetUint(n)
	case reflect.Float32, reflect.Float64:
		n, err := strconv.ParseFloat(s, bits)
		if err != nil {
			return fmt.Errorf("cannot use %q as %s: %w", s, dst.Type(), err)
		}
		dst.SetFloat(n)
	}
	return nil
}

// decode kintone DATETIME (RFC 3339), DATE ("YYYY-MM-DD") and TIME ("HH:MM").
func decodeTime(raw json.RawMessage, dst reflect.Value) error {
	s, err := scalarString(raw)
	if err != nil {
		return err
	}
	if s == "" {
		dst.Set(reflect.Zero(dst.Type()))
		return nil
	}
	for _, layout := range timeLayouts {
		if tm, err := time.Parse(layout, s); err == nil {
			if layout == time.RFC3339 {
				tm = tm.UTC()
			}
			dst.Set(reflect.ValueOf(tm))
			return nil
		}
	}
	return fmt.Errorf("cannot parse %q as kintone date/time", s)
}

func decodeJsonNumber(raw json.RawMessage, dst reflect.Value) error {
	s, err := scalarString(raw)
	if err != nil {
		return err
	}
	s = strings.TrimSpace(s)
	if s != "" {
		if _, err := strconv.ParseFloat(s, 64); err != nil {
			return fmt.Errorf("invalid number: %q", s)
		}
	}
	dst.SetString(s)
	return nil
}
