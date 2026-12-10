package kinon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	TagName = "kinon"
)

var (
	timeType        = reflect.TypeFor[time.Time]()
	jsonNumberType  = reflect.TypeFor[json.Number]()
	rawMessageType  = reflect.TypeFor[json.RawMessage]()
	unmarshalerType = reflect.TypeFor[json.Unmarshaler]()
	marshalerType   = reflect.TypeFor[json.Marshaler]()

	knownTypes = combineSets(
		readOnlyTypes,
		setOf(
			"SINGLE_LINE_TEXT",
			"MULTI_LINE_TEXT",
			"RICH_TEXT",
			"NUMBER",
			"CHECK_BOX",
			"RADIO_BUTTON",
			"MULTI_SELECT",
			"DROP_DOWN",
			"USER_SELECT",
			"ORGANIZATION_SELECT",
			"GROUP_SELECT",
			"DATE",
			"TIME",
			"DATETIME",
			"LINK",
			"FILE",
			"SUBTABLE",
		),
	)

	readOnlyTypes = setOf(
		"RECORD_NUMBER",
		"__ID__",
		"__REVISION__",
		"CALC",
		"CREATOR",
		"CREATED_TIME",
		"MODIFIER",
		"UPDATED_TIME",
		"CATEGORY",
		"STATUS",
		"STATUS_ASSIGNEE",
	)

	noValueTypes = setOf(
		"REFERENCE_TABLE",
		"LABEL",
		"SPACER",
		"HR",
		"GROUP",
	)

	structCache sync.Map

	dateLayout = "2006-01-02"
	timeLayout = "15:04"

	timeLayouts = []string{time.RFC3339, dateLayout, timeLayout}
)

type fieldInfo struct {
	index       []int
	code        string
	kintoneType string
	omitEmpty   bool
	readOnly    bool
}

type structInfo struct {
	fields []*fieldInfo
	byCode map[string]*fieldInfo
	rowID  *fieldInfo // for subtables
	tagged bool
}

type cacheEntry struct {
	si  *structInfo
	err error
}

func (si *structInfo) collect(t reflect.Type, parent []int) error {
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		tag, tagged := sf.Tag.Lookup(TagName)
		index := append(append([]int(nil), parent...), i)

		// flatten untagged embedded structs like encoding/json does.
		if sf.Anonymous && !tagged && sf.Type.Kind() == reflect.Struct && sf.Type != timeType {
			if err := si.collect(sf.Type, index); err != nil {
				return err
			}
			continue
		}
		if !tagged || tag == "-" {
			continue
		}
		if !sf.IsExported() {
			return fmt.Errorf("field %s: kinon tag on unexported field", sf.Name)
		}

		fi, isRowID, err := parseTag(tag)
		if err != nil {
			return fmt.Errorf("field %s: %w", sf.Name, err)
		}
		fi.index = index

		if isRowID {
			if si.rowID != nil {
				return fmt.Errorf("field %s: duplicate rowid field", sf.Name)
			}
			switch sf.Type.Kind() {
			case reflect.String, reflect.Int, reflect.Int8,
				reflect.Int16, reflect.Int32, reflect.Int64,
				reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			default:
				return fmt.Errorf("field %s: rowid must be a string or integer type, got %s", sf.Name, sf.Type)
			}
			si.rowID = fi
			continue
		}
		if _, dup := si.byCode[fi.code]; dup {
			return fmt.Errorf("field %s: duplicate kinon field code %q", sf.Name, fi.code)
		}
		si.byCode[fi.code] = fi
		si.fields = append(si.fields, fi)
	}
	return nil
}

func combineSets(maps ...map[string]bool) map[string]bool {
	result := make(map[string]bool)
	for _, m := range maps {
		for k, v := range m {
			result[k] = v
		}
	}
	return result
}

func parseTag(tag string) (fi *fieldInfo, isRowID bool, err error) {
	parts := strings.Split(tag, ",")
	fi = &fieldInfo{code: parts[0]}
	for _, p := range parts[1:] {
		switch {
		case p == "omitempty":
			fi.omitEmpty = true
		case p == "readonly":
			fi.readOnly = true
		case p == "rowid":
			isRowID = true
		case strings.HasPrefix(p, "type="):
			ty := strings.TrimPrefix(p, "type=")
			if noValueTypes[ty] {
				return nil, false, fmt.Errorf("type %s has no value", ty)
			}
			if !knownTypes[ty] {
				return nil, false, fmt.Errorf("unknown type %q", ty)
			}
			fi.kintoneType = ty
			if readOnlyTypes[ty] {
				fi.readOnly = true
			}
		default:
			return nil, false, fmt.Errorf("unknown tag option %q", p)
		}
	}
	if isRowID {
		if fi.kintoneType != "" {
			return nil, false, fmt.Errorf("rowid field must have an empty code: `kinon:\",rowid\"`")
		}
	} else if fi.code == "" {
		return nil, false, fmt.Errorf("empty kintone field code")
	}
	return fi, isRowID, nil
}

func setOf(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, i := range items {
		m[i] = true
	}
	return m
}

func structInfoFor(t reflect.Type) (*structInfo, error) {
	if e, ok := structCache.Load(t); ok {
		ce := e.(cacheEntry)
		return ce.si, ce.err
	}
	si := &structInfo{byCode: map[string]*fieldInfo{}}
	var err error
	if cerr := si.collect(t, nil); cerr != nil {
		err = fmt.Errorf("kinon: %s: %w", t, cerr)
		si = nil
	} else {
		si.tagged = len(si.fields) > 0 || si.rowID != nil
	}
	structCache.Store(t, cacheEntry{si: si, err: err})
	return si, err
}

func subtableElem(t reflect.Type) (elem reflect.Type, isPtr, ok bool, err error) {
	if t.Kind() != reflect.Slice {
		return nil, false, false, nil
	}
	e := t.Elem()
	if e.Kind() == reflect.Pointer {
		e = e.Elem()
		isPtr = true
	}
	if e.Kind() != reflect.Struct || e == timeType {
		return nil, false, false, nil
	}
	si, err := structInfoFor(e)
	if err != nil {
		return nil, false, false, err
	}
	if !si.tagged {
		return nil, false, false, nil
	}
	return e, isPtr, true, nil
}

func isNumberKind(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

func isNull(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) == 0 || bytes.Equal(t, []byte("null"))
}

func isEmptyString(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte(`""`))
}

func isEmptyValue(v reflect.Value) bool {
	if v.Type() == timeType {
		return v.Interface().(time.Time).IsZero()
	}
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool:
		return !v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return v.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return v.Float() == 0
	case reflect.Interface, reflect.Pointer:
		return v.IsNil()
	}
	return false
}

func isSubtableType(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	_, _, ok, err := subtableElem(t)
	return err == nil && ok
}

func scalarString(raw json.RawMessage) (string, error) {
	t := bytes.TrimSpace(raw)
	if isNull(t) {
		return "", nil
	}
	if t[0] == '"' {
		var s string
		err := json.Unmarshal(t, &s)
		return s, err
	}
	return string(t), nil
}

func rowIDString(v reflect.Value) string {
	switch v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if v.Int() == 0 {
			return ""
		}
		return strconv.FormatInt(v.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v.Uint() == 0 {
			return ""
		}
		return strconv.FormatUint(v.Uint(), 10)
	}
	return ""
}

func formatNumber(v reflect.Value) (string, error) {
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(v.Uint(), 10), nil
	case reflect.Float32, reflect.Float64:
		f := v.Float()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", fmt.Errorf("cannot encode %v as a kintone number", f)
		}
		bits := 64
		if v.Kind() == reflect.Float32 {
			bits = 32
		}
		return strconv.FormatFloat(f, 'f', -1, bits), nil
	}
	return "", fmt.Errorf("not a number: %s", v.Type())
}

func hasUnmarshaler(t reflect.Type) bool {
	return t.Implements(unmarshalerType) || reflect.PointerTo(t).Implements(unmarshalerType)
}

func hasMarshaler(t reflect.Type) bool {
	return t.Implements(marshalerType) || reflect.PointerTo(t).Implements(marshalerType)
}
