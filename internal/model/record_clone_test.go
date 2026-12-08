package model

import (
	"reflect"
	"strconv"
	"testing"
	"time"
)

// A record's clone shares nothing with it: every value reachable from a
// record filled to its leaves (each pointer set, each slice and map with
// an element) is changed in the clone, and the record stays as it was.
// A field added to ChatRecord, or to a type it holds, that Clone leaves
// shared fails here, as does one the walk can't fill.
func TestCloneSharesNothing(t *testing.T) {
	filled := func() ChatRecord {
		var r ChatRecord
		n := 0
		fill(t, reflect.ValueOf(&r).Elem(), &n)
		return r
	}
	r, want := filled(), filled()
	c := r.Clone()
	if !reflect.DeepEqual(c, r) {
		t.Fatal("the clone differs from the record")
	}
	change(t, reflect.ValueOf(&c).Elem())
	if reflect.DeepEqual(c, r) {
		t.Fatal("changing the clone changed nothing")
	}
	got, kept := reflect.ValueOf(r), reflect.ValueOf(want)
	for i := range got.NumField() {
		if !reflect.DeepEqual(got.Field(i).Interface(), kept.Field(i).Interface()) {
			t.Errorf("%s is shared with the clone", got.Type().Field(i).Name)
		}
	}
	if !reflect.DeepEqual(ChatRecord{}.Clone(), ChatRecord{}) {
		t.Error("an empty record's clone isn't empty")
	}
	empty := ChatRecord{Pulls: []ChatGitHub{}, Picks: map[string]string{}}
	if !reflect.DeepEqual(empty.Clone(), empty) {
		t.Error("empty slices and maps aren't kept empty, not nil")
	}
}

var timeType = reflect.TypeFor[time.Time]()

// fill gives v and every value it reaches a value, each leaf its own (n
// counts them), the same for the same type every time.
func fill(t *testing.T, v reflect.Value, n *int) {
	t.Helper()
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(t, v.Elem(), n)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		for i := range v.Len() {
			fill(t, v.Index(i), n)
		}
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		k, e := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fill(t, k, n)
		fill(t, e, n)
		v.SetMapIndex(k, e)
	case reflect.Struct:
		if v.Type() == timeType {
			*n++
			v.Set(reflect.ValueOf(time.Unix(int64(*n), 0)))
			return
		}
		for sf, f := range v.Fields() {
			if !sf.IsExported() {
				t.Fatalf("%s has an unexported field, %s, which the walk can't reach", v.Type(), sf.Name)
			}
			fill(t, f, n)
		}
	case reflect.Array:
		for i := range v.Len() {
			fill(t, v.Index(i), n)
		}
	default:
		leaf(t, v, n)
	}
}

// change gives every leaf v reaches another value, in place: through
// the pointers, slices and maps v holds, not by putting in new ones.
func change(t *testing.T, v reflect.Value) {
	t.Helper()
	switch v.Kind() {
	case reflect.Pointer:
		change(t, v.Elem())
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			change(t, v.Index(i))
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			e := reflect.New(v.Type().Elem()).Elem()
			e.Set(v.MapIndex(k))
			change(t, e)
			v.SetMapIndex(k, e)
		}
	case reflect.Struct:
		if v.Type() == timeType {
			v.Set(reflect.ValueOf(v.Interface().(time.Time).Add(time.Second)))
			return
		}
		for _, f := range v.Fields() {
			change(t, f)
		}
	case reflect.String:
		v.SetString(v.String() + "+")
	case reflect.Bool:
		v.SetBool(!v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(v.Int() + 1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(v.Uint() + 1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(v.Float() + 1)
	default:
		t.Fatalf("a %s (%s) can't be cloned by copying", v.Type(), v.Kind())
	}
}

// leaf sets a plain value to one of its own, the next of n.
func leaf(t *testing.T, v reflect.Value, n *int) {
	t.Helper()
	*n++
	switch v.Kind() {
	case reflect.String:
		v.SetString("v" + strconv.Itoa(*n))
	case reflect.Bool:
		v.SetBool(*n%2 == 1)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		v.Set(reflect.ValueOf(*n % 100).Convert(v.Type()))
	default:
		t.Fatalf("a %s (%s) can't be cloned by copying", v.Type(), v.Kind())
	}
}
