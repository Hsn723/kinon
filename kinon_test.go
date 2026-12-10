package kinon

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

type testRow struct {
	ID   int64    `kinon:",rowid"`
	Item string   `kinon:"item,type=SINGLE_LINE_TEXT"`
	Qty  int      `kinon:"qty,type=NUMBER"`
	Tags []string `kinon:"tags,type=CHECK_BOX"`
}

type testRecord struct {
	ID       int64     `kinon:"$id,type=__ID__"`
	Revision int       `kinon:"$revision,type=__REVISION__"`
	Name     string    `kinon:"名前,type=SINGLE_LINE_TEXT"`
	Price    float64   `kinon:"price,type=NUMBER"`
	OptQty   *int      `kinon:"opt_qty,type=NUMBER"`
	Created  time.Time `kinon:"created,type=CREATED_TIME"`
	Due      time.Time `kinon:"due,type=DATE"`
	Owners   []Entity  `kinon:"owners,type=USER_SELECT"`
	Files    []File    `kinon:"files,type=FILE"`
	Choice   string    `kinon:"choice,type=DROP_DOWN"`
	Notes    string    `kinon:"notes,type=MULTI_LINE_TEXT,omitempty"`
	Lines    []testRow `kinon:"lines,type=SUBTABLE"`
	Ignored  string
}

type testSmall struct {
	Name string `kinon:"name"`
}

const (
	testRecordJSON = `{
		"$id": {"type": "__ID__", "value": "1"},
		"$revision": {"type": "__REVISION__", "value": "5"},
		"名前": {"type": "SINGLE_LINE_TEXT", "value": "テスト"},
		"price": {"type": "NUMBER", "value": "99.99"},
		"opt_qty": {"type": "NUMBER", "value": "7"},
		"created": {"type": "CREATED_TIME", "value": "2026-01-01T12:00:00Z"},
		"due": {"type": "DATE", "value": "2026-12-31"},
		"owners": {"type": "USER_SELECT", "value":[{"code":"user1","name":"User One"}]},
		"files":{"type":"FILE","value":[{"contentType":"text/plain","fileKey":"abc123","name":"file.txt","size":"1234"}]},
		"choice": {"type": "DROP_DOWN", "value": "Option1"},
		"notes": {"type": "MULTI_LINE_TEXT", "value": "Some notes"},
		"unmapped": {"type": "SINGLE_LINE_TEXT", "value": "This field is not mapped to the struct"},
		"lines": {"type": "SUBTABLE", "value":[
			{"id":"1","value":{"item":{"type":"SINGLE_LINE_TEXT","value":"Item A"},"qty":{"type":"NUMBER","value":"10"},"tags": {"type":"CHECK_BOX","value":["選択肢1"]}}}
		]}
	}`
)

func testGeneric(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("invalid JSON: %s: %v", b, err)
	}
	return m
}

func testMustUnmarshal(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

func testMustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func testMustMarshalForWrite(t *testing.T, v any) []byte {
	t.Helper()
	b, err := MarshalForWrite(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestUnmarshal(t *testing.T) {
	t.Parallel()
	var r testRecord
	testMustUnmarshal(t, []byte(testRecordJSON), &r)

	if r.ID != 1 || r.Revision != 5 {
		t.Errorf("expected id/revision 1/5, got %d/%d", r.ID, r.Revision)
	}
	if r.Name != "テスト" || r.Price != 99.99 {
		t.Errorf("expected name/price テスト/99.99, got %s/%f", r.Name, r.Price)
	}
	if r.OptQty == nil || *r.OptQty != 7 {
		t.Errorf("expected opt_qty 7, got %v", r.OptQty)
	}
	if !r.Created.Equal(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("expected created 2026-01-01T12:00:00Z, got %s", r.Created)
	}
	if !r.Due.Equal(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("expected due 2026-12-31, got %s", r.Due)
	}
	if len(r.Owners) != 1 || r.Owners[0].Code != "user1" || r.Owners[0].Name != "User One" {
		t.Errorf("expected owners [{user1 User One}], got %v", r.Owners)
	}
	if len(r.Files) != 1 || r.Files[0].FileKey != "abc123" {
		t.Errorf("expected files [{abc123}], got %v", r.Files)
	}
	if r.Choice != "Option1" {
		t.Errorf("expected choice Option1, got %s", r.Choice)
	}
	if r.Notes != "Some notes" {
		t.Errorf("expected notes 'Some notes', got %s", r.Notes)
	}
	if len(r.Lines) != 1 || r.Lines[0].Item != "Item A" || r.Lines[0].Qty != 10 {
		t.Errorf("expected lines [{Item A 10}], got %v", r.Lines)
	}
	if r.Ignored != "" {
		t.Errorf("expected ignored field to be empty, got %s", r.Ignored)
	}
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	var r testRecord
	testMustUnmarshal(t, []byte(testRecordJSON), &r)
	out, err := Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	expect := testGeneric(t, []byte(testRecordJSON))
	delete(expect, "unmapped")

	if actual := testGeneric(t, out); !reflect.DeepEqual(actual, expect) {
		t.Errorf("round-trip mismatch:\nexpected: %v\nactual:   %v", expect, actual)
	}
}

func TestMarshalForWriteOmitsReadOnly(t *testing.T) {
	t.Parallel()
	var r testRecord
	testMustUnmarshal(t, []byte(testRecordJSON), &r)
	out := testMustMarshalForWrite(t, r)
	actual := testGeneric(t, out)
	for _, k := range []string{"$id", "$revision", "created"} {
		if _, ok := actual[k]; ok {
			t.Errorf("%s should be omitted in write mode", k)
		}
	}
	if _, ok := actual["名前"]; !ok {
		t.Errorf("名前 missing in write output: %s", out)
	}
}

func TestEmptyValues(t *testing.T) {
	t.Parallel()

	in := `{
	"opt_qty": {"type": "NUMBER", "value": ""},
	"due": {"type": "DATE", "value":null},
	"choice": {"type": "DROP_DOWN", "value": null},
	"owners": {"type": "USER_SELECT", "value": []},
	"price": {"type": "NUMBER", "value": ""}
	}`
	var r testRecord
	testMustUnmarshal(t, []byte(in), &r)
	if r.OptQty != nil || !r.Due.IsZero() || r.Choice != "" || len(r.Owners) != 0 || r.Price != 0 {
		t.Errorf("unexpected: %+v", r)
	}
	out := testMustMarshal(t, r)
	actual := testGeneric(t, out)
	if v := actual["opt_qty"].(map[string]any)["value"]; v != nil {
		t.Errorf("nil *int should marshal to null, got %v", v)
	}
	if v, ok := actual["files"].(map[string]any)["value"].([]any); !ok || len(v) != 0 {
		t.Errorf("nil slice should marshal to [], got %v", actual["files"])
	}
}

func TestDisallowUnknownFields(t *testing.T) {
	var r testRecord
	err := Encoder{DisallowUnknownFields: true}.Unmarshal([]byte(testRecordJSON), &r)
	if err == nil {
		t.Fatal("expected error for unknown field, got nil")
	}
}

func TestErrorPathIncludesSubtableRow(t *testing.T) {
	in := `{
	"lines": {"type": "SUBTABLE", "value":[
		{"id":"1","value":
			{"qty": {"type":"NUMBER","value":"illegal"}}
		}
	]}
	}`
	var r testRecord
	err := Unmarshal([]byte(in), &r)
	if err == nil || !strings.Contains(err.Error(), "lines[0].qty") {
		t.Errorf("expected path lines[0].qty in error, got %v", err)
	}
}

func TestUnmarshalSlice(t *testing.T) {
	t.Parallel()
	in := `{
	"records": [
		{"name":{"type":"SINGLE_LINE_TEXT","value":"Alice"}},
		{"name":{"type":"SINGLE_LINE_TEXT","value":"Bob"}}
	],
	"totalCount": 2
	}`
	var vals []testSmall
	testMustUnmarshal(t, []byte(in), &vals)
	if len(vals) != 2 || vals[0].Name != "Alice" || vals[1].Name != "Bob" {
		t.Errorf("unexpected slice: %+v", vals)
	}
	var ptrs []*testSmall
	testMustUnmarshal(t, []byte(in), &ptrs)
	if len(ptrs) != 2 || ptrs[0].Name != "Alice" || ptrs[1].Name != "Bob" {
		t.Errorf("unexpected slice of pointers: %+v", ptrs)
	}
}

func TestUnmarshalBareArray(t *testing.T) {
	t.Parallel()
	in := `[
		{"name":{"type":"SINGLE_LINE_TEXT","value":"Alice"}}
	]`
	var vals []testSmall
	testMustUnmarshal(t, []byte(in), &vals)
	if len(vals) != 1 || vals[0].Name != "Alice" {
		t.Errorf("unexpected slice: %+v", vals)
	}
}

func TestUnmarshalWrappedRecord(t *testing.T) {
	t.Parallel()
	bare := `{"name":{"type":"SINGLE_LINE_TEXT","value":"Alice"}}`
	wrapped := `{"record":` + bare + `}`
	var bareVal, wrappedVal testSmall
	testMustUnmarshal(t, []byte(bare), &bareVal)
	testMustUnmarshal(t, []byte(wrapped), &wrappedVal)
	if bareVal != wrappedVal {
		t.Errorf("expected same result for bare and wrapped record, got %+v and %+v", bareVal, wrappedVal)
	}
}

func TestFieldNamedRecordIsNotUnwrapped(t *testing.T) {
	t.Parallel()
	type withRecordField struct {
		Rec string `kinon:"record"`
	}
	bare := `{"record":{"type":"SINGLE_LINE_TEXT","value":"Foo"}}`
	wrapped := `{"record":{"record":{"type":"SINGLE_LINE_TEXT","value":"Foo"}}}`
	var bareVal, wrappedVal withRecordField
	testMustUnmarshal(t, []byte(bare), &bareVal)
	testMustUnmarshal(t, []byte(wrapped), &wrappedVal)
	if bareVal != wrappedVal {
		t.Errorf("expected same result for bare and wrapped record, got %+v and %+v", bareVal, wrappedVal)
	}
	if bareVal.Rec != "Foo" {
		t.Errorf("expected field named 'record' to be unmarshaled, got %+v", bareVal.Rec)
	}
}

func TestFieldNamedTypeOrValue(t *testing.T) {
	type tv struct {
		Type  string `kinon:"type"`
		Value string `kinon:"value"`
	}
	in := `{
	"record": {
	"type": {"type":"SINGLE_LINE_TEXT","value":"T"},
	"value": {"type":"SINGLE_LINE_TEXT","value":"V"}
	}}`

	var v tv
	if err := Unmarshal([]byte(in), &v); err != nil || v.Type != "T" || v.Value != "V" {
		t.Errorf("expected type/value to be unmarshaled, got %+v, err=%v", v, err)
	}
}

func TestRichTextHTMLUnescaped(t *testing.T) {
	t.Parallel()
	type rt struct {
		Body string `kinon:"body,type=RICH_TEXT"`
	}
	out := testMustMarshal(t, rt{Body: `<a href="https://example.com">x</a>`})
	if strings.Contains(string(out), `\u003c`) {
		t.Errorf("expected rich text HTML to be unescaped, got %s", out)
	}
}

func TestBadTagsRejected(t *testing.T) {
	t.Parallel()
	type nope struct {
		A string `kinon:"a,type=NOPE"`
	}
	type dup struct {
		A string `kinon:"a"`
		B string `kinon:"a"`
	}
	type noValue struct {
		A string `kinon:"a,type=GROUP"`
	}
	cases := map[string]any{
		"unknown type":   &nope{},
		"duplicate code": &dup{},
		"no value type":  &noValue{},
	}
	for title, v := range cases {
		if err := Unmarshal([]byte(`{}`), v); err == nil {
			t.Errorf("%s: expected error for bad tag, got nil", title)
		}
	}
}
