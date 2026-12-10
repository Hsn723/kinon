# kinon

> [!WARNING]
> Kintone is a trademark of Cybozu, Inc. This project is not affiliated or officially endorsed by Cybozu, Inc. or Kintone Corporation. Please do not send requests for additional features or bug fixes to account manager or customer support.

An encoding library for kintone REST API objects similar to encoding/json.

The kintone record REST API returns a JSON object that contains additional metadata such as the field type internal to the kintone application. While fields can be retrieved individually with an SDK like go-kintone, they are difficult to work with when several fields need to be mapped to a go struct, for instance when mapping kintone application fields to a kubernetes custom resource. This library provides an encoded to easily (un)marshal kintone records to go structs.

## Usage

Add struct tags to any regular go struct and call the `Marshal`/`Unmarshal` functions as necessary.

```go
import (
    "github.com/hsn723/kinon"
)

type MyStruct struct {
    ID   int64  `kinon:"$id,type=__ID__" json:"id"`
    Name string `kinon:"名前,type=SINGLE_LINE_TEXT" json:"name"`
}

func main() {
    in := `{}"$id": {"type": "__ID__", "value": "1"},"名前": {"type": "SINGLE_LINE_TEXT", "value": "テスト"}}` // some API response
    var m MyStruct
    err := kinon.Unmarshal(t, []byte(in), &m)
    // ...
}
```
