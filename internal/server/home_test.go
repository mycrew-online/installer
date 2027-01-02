package server

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// The front page's choices: null is the page's own choice, an empty list is
// the player's, and what the page cannot have written is dropped.
func TestHomeSettings(t *testing.T) {
	read := func(s string) settings {
		t.Helper()
		var v settings
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			t.Fatal(err)
		}
		v.tidy()
		return v
	}
	v := read(`{"home":["news","-tools"],"quick":[],"theme":"dark"}`)
	if !slices.Equal(v.Home, []string{"news", "-tools"}) || v.Quick == nil || len(v.Quick) != 0 || v.Theme != "dark" {
		t.Errorf("kept as chosen: %+v", v)
	}
	if v := read(`{"home":null,"theme":"pink"}`); v.Home != nil || v.Quick != nil || v.Theme != "" {
		t.Errorf("back to the usual: %+v", v)
	}
	if v := read(`{"quick":["` + strings.Repeat("x", 41) + `"]}`); v.Quick != nil {
		t.Errorf("too long a name was kept: %q", v.Quick)
	}
}
