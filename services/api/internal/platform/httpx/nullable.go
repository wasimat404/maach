package httpx

import (
	"bytes"
	"encoding/json"
	"reflect"

	"github.com/go-playground/validator/v10"
)

// Nullable is a PATCH field for a column that can be cleared. A plain pointer
// cannot tell "the client left this out" from "the client sent null"; this can:
//
//	absent        Set == false               leave the column alone
//	"grade": null Set == true, Value == nil  clear the column
//	"grade": "A"  Set == true, Value == &"A" write the value
//
// `validate` tags on a Nullable[string] or Nullable[int32] field apply to the
// value when there is one, so write them as `omitempty,max=40`.
type Nullable[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON implements json.Unmarshaler. encoding/json calls it for an
// explicit null as well, which is the whole point.
func (n *Nullable[T]) UnmarshalJSON(data []byte) error {
	n.Set = true
	n.Value = nil
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	n.Value = &v
	return nil
}

// registerNullable teaches the validator to look through the Nullable types
// used in request bodies. A cleared or absent field validates as nil.
func registerNullable(v *validator.Validate) {
	v.RegisterCustomTypeFunc(func(field reflect.Value) any {
		switch n := field.Interface().(type) {
		case Nullable[string]:
			if n.Value != nil {
				return *n.Value
			}
		case Nullable[int32]:
			if n.Value != nil {
				return *n.Value
			}
		}
		return nil
	}, Nullable[string]{}, Nullable[int32]{})
}
