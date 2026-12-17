package gomcppostgresreadonly

import (
	"reflect"
	"testing"
)

func TestConcreteVariants(t *testing.T) {
	if _, ok := concrete(reflect.Value{}); ok {
		t.Fatal("an invalid value must not unwrap")
	}
	var nilIf any
	if _, ok := concrete(reflect.ValueOf(&nilIf).Elem()); ok {
		t.Fatal("a nil interface must not unwrap")
	}
	v, ok := concrete(reflect.ValueOf(&struct{ A int }{A: 1}))
	if !ok || v.Kind() != reflect.Struct {
		t.Fatalf("concrete = %v, %v", v, ok)
	}
}

func TestUnwrapOneofVariants(t *testing.T) {
	type plain struct{ A int }
	if got := unwrapOneof(reflect.ValueOf(plain{A: 1})); got.Type().Name() != "plain" {
		t.Fatalf("non-wrapper struct changed: %v", got.Type())
	}
	type multi struct{ A, B *int }
	n := 1
	if got := unwrapOneof(reflect.ValueOf(multi{&n, &n})); got.Type().Name() != "multi" {
		t.Fatalf("struct with two members must stay: %v", got.Type())
	}
	type Node_X struct{ X *int }
	if got := unwrapOneof(reflect.ValueOf(Node_X{X: &n})); got.Kind() != reflect.Int {
		t.Fatalf("wrapper must unwrap to its member, got %v", got.Kind())
	}
	type nodeNil struct{ X *int }
	if got := unwrapOneof(reflect.ValueOf(nodeNil{})); got.Type().Name() != "nodeNil" {
		t.Fatalf("nil member must keep the wrapper, got %v", got.Type())
	}
}

func TestPayloadVariants(t *testing.T) {
	type w struct {
		S []int
		N int
	}
	if v, ok := payload(reflect.ValueOf(w{S: []int{1}})); !ok || v.Kind() != reflect.Slice {
		t.Fatalf("slice member not selected: %v, %v", v, ok)
	}
	if v, ok := payload(reflect.ValueOf(w{N: 3})); !ok || v.Int() != 3 {
		t.Fatalf("scalar member not selected: %v, %v", v, ok)
	}
	if _, ok := payload(reflect.ValueOf(w{})); ok {
		t.Fatal("an empty wrapper must have no payload")
	}
}

func TestNodePayloadNonNode(t *testing.T) {
	type box struct{ N int }
	if _, ok := nodePayload(reflect.ValueOf(box{N: 1})); ok {
		t.Fatal("a struct without a Node member must have no payload")
	}
}

func TestStatementNameVariants(t *testing.T) {
	if _, ok := statementName(reflect.ValueOf(1)); ok {
		t.Fatal("a non-struct value must have no statement name")
	}
	type box struct{ N int }
	if _, ok := statementName(reflect.ValueOf(box{N: 1})); ok {
		t.Fatal("a struct without a statement node must have no statement name")
	}
}

func TestToolJSONMarshalError(t *testing.T) {
	res := toolJSON(struct{ Ch chan int }{})
	if !res.IsError {
		t.Fatalf("toolJSON must report encoding failures, got %+v", res)
	}
}

func TestRPCResultMarshalError(t *testing.T) {
	resp := (&Server{}).rpcResult([]byte("1"), make(chan int))
	if resp == nil {
		t.Fatal("rpcResult must answer even when encoding fails")
	}
}
