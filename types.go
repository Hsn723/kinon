package kinon

// Entity is the {code, name} object used by some built-in kintone field types representing entities.
type Entity struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// File is one element of an attaclement (FILE) field.
type File struct {
	ContentType string `json:"contentType,omitempty"`
	FileKey     string `json:"fileKey"`
	Name        string `json:"name,omitempty"`
	Size        int64  `json:"size,string,omitempty"` // kintone wants a string
}

func (in *Entity) DeepCopyInto(out *Entity) { *out = *in }

func (in *Entity) DeepCopy() *Entity {
	if in == nil {
		return nil
	}
	out := new(Entity)
	in.DeepCopyInto(out)
	return out
}

func (in *File) DeepCopyInto(out *File) { *out = *in }

func (in *File) DeepCopy() *File {
	if in == nil {
		return nil
	}
	out := new(File)
	in.DeepCopyInto(out)
	return out
}
