package types

import (
	"encoding/json"
	"testing"
)

func TestBigIntJSON(t *testing.T) {
	for _, raw := range []string{`"9007199254740993"`, `9007199254740993`} {
		var id BigInt
		if err := json.Unmarshal([]byte(raw), &id); err != nil {
			t.Fatal(err)
		}
		out, err := json.Marshal(id)
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != `"9007199254740993"` {
			t.Fatalf("precision: %s", out)
		}
	}
	for _, raw := range []string{`null`, `1.2`, `"bad"`, `9223372036854775808`} {
		var id BigInt
		if json.Unmarshal([]byte(raw), &id) == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}
