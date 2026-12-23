package mcpserver

import (
	"encoding/json"
	"reflect"
	"testing"
)

type coerceInner struct {
	Count int `json:"count"`
}

type coerceInput struct {
	Small  int8          `json:"small"`
	Big    int64         `json:"big"`
	Huge   uint64        `json:"huge"`
	Name   string        `json:"name"`
	Inner  coerceInner   `json:"inner"`
	Ptr    *coerceInner  `json:"ptr"`
	List   []int         `json:"list"`
	Nested []coerceInner `json:"nested"`
}

func normalize(t *testing.T, raw string) map[string]json.RawMessage {
	t.Helper()
	out, _ := normalizeArguments(json.RawMessage(raw), reflect.TypeOf(coerceInput{}))
	var values map[string]json.RawMessage
	if err := json.Unmarshal(out, &values); err != nil {
		t.Fatal(err)
	}
	return values
}

func TestCoerceKeepsExactLargeIntegers(t *testing.T) {
	values := normalize(t, `{"big":"9007199254740993","huge":"18446744073709551615"}`)
	if string(values["big"]) != "9007199254740993" || string(values["huge"]) != "18446744073709551615" {
		t.Fatalf("values = %s %s", values["big"], values["huge"])
	}
	values = normalize(t, `{"big":9007199254740993}`)
	if string(values["big"]) != "9007199254740993" {
		t.Fatalf("number rewritten: %s", values["big"])
	}
}

func TestCoerceLeavesOutOfRangeAndFractionalForValidation(t *testing.T) {
	for _, raw := range []string{
		`{"big":"9223372036854775808"}`,
		`{"big":"5.5"}`,
		`{"big":5.5}`,
		`{"small":"128"}`,
		`{"huge":"-1"}`,
		`{"huge":"18446744073709551616"}`,
	} {
		out, changed := normalizeArguments(json.RawMessage(raw), reflect.TypeOf(coerceInput{}))
		if changed || string(out) != raw {
			t.Fatalf("%s was rewritten to %s", raw, out)
		}
	}
}

func TestCoerceAcceptsIntegralDecimalsAndBounds(t *testing.T) {
	values := normalize(t, `{"big":"10.0","small":"-128","huge":"1e3"}`)
	if string(values["big"]) != "10" || string(values["small"]) != "-128" || string(values["huge"]) != "1000" {
		t.Fatalf("values = %s %s %s", values["big"], values["small"], values["huge"])
	}
}

func TestCoerceMatchesFieldsCaseInsensitivelyAndNested(t *testing.T) {
	values := normalize(t, `{"BIG":"7","inner":{"COUNT":"3"},"ptr":{"count":"4"},"list":["1","2"],"nested":[{"count":"5"}]}`)
	if string(values["BIG"]) != "7" {
		t.Fatalf("BIG = %s", values["BIG"])
	}
	checks := map[string]string{"inner": `{"COUNT":3}`, "ptr": `{"count":4}`, "list": `[1,2]`, "nested": `[{"count":5}]`}
	for name, want := range checks {
		if string(values[name]) != want {
			t.Fatalf("%s = %s, want %s", name, values[name], want)
		}
	}
}
