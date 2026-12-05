package keymap

import (
	"slices"
	"strings"
	"testing"
)

func TestDefaultsHaveNoConflicts(t *testing.T) {
	m := Default()
	if cs := m.conflicts(); len(cs) > 0 {
		t.Fatalf("default keys conflict: %+v", cs)
	}
	seen := map[Action]bool{}
	for _, d := range Defaults {
		if seen[d.Action] {
			t.Errorf("action %q defined twice", d.Action)
		}
		seen[d.Action] = true
		for _, k := range d.Keys {
			if err := CheckKey(k); err != nil {
				t.Errorf("default key of %s: %v", d.Action, err)
			}
		}
	}
}

func TestApply(t *testing.T) {
	tests := []struct {
		name    string
		set     map[string][]string
		check   map[Action][]string
		problem string
	}{
		{
			name:  "replace keys",
			set:   map[string][]string{"copy": {"C"}},
			check: map[Action][]string{"copy": {"C"}},
		},
		{
			name:  "turn off",
			set:   map[string][]string{"delete": {}},
			check: map[Action][]string{"delete": {}},
		},
		{
			name:  "set key takes it from a default nav key",
			set:   map[string][]string{"copy": {"j"}},
			check: map[Action][]string{"copy": {"j"}, "down": {"down"}},
		},
		{
			name:  "set key takes it from a default of its own scope",
			set:   map[string][]string{"copy": {"m"}},
			check: map[Action][]string{"copy": {"m"}, "move": nil},
		},
		{
			// No popup reads both, so r renames in a pane and keeps both
			// files when a job asks.
			name:  "scopes that do not meet keep their keys",
			set:   map[string][]string{"rename": {"r"}},
			check: map[Action][]string{"rename": {"r"}, "keep_both": {"r"}},
		},
		{
			name:    "two set actions on one key",
			set:     map[string][]string{"copy": {"x"}, "move": {"x"}},
			problem: `keys.move: "x" is also copy's key`,
		},
		{
			name:    "unknown action",
			set:     map[string][]string{"cpoy": {"x"}},
			problem: `"cpoy" is not an action; did you mean "copy"?`,
		},
		{
			name:    "shifted letter",
			set:     map[string][]string{"delete": {"shift+d"}},
			problem: `write "D"`,
		},
		{
			name:    "fixed key",
			set:     map[string][]string{"quit": {"ctrl+c"}},
			problem: "fixed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, ps := Apply(Default(), tt.set)
			if tt.problem != "" {
				if len(ps) == 0 || !strings.Contains(ps[0].Message, tt.problem) {
					t.Fatalf("problems = %+v; want one containing %q", ps, tt.problem)
				}
				return
			}
			if len(ps) > 0 {
				t.Fatalf("problems = %+v", ps)
			}
			for a, want := range tt.check {
				if got := m.Keys(a); !slices.Equal(got, want) && (len(got) != 0 || len(want) != 0) {
					t.Errorf("Keys(%s) = %q; want %q", a, got, want)
				}
			}
		})
	}
}

func TestMatches(t *testing.T) {
	m := Default()
	if !m.Matches("delete", "D") || m.Matches("delete", "d") {
		t.Error("delete should match D only")
	}
	if got := m.Actions(ScopeConflict); !slices.Equal(got, []Action{"overwrite", "skip", "keep_both"}) {
		t.Errorf("Actions(conflict) = %v", got)
	}
}

func TestCheckKey(t *testing.T) {
	tests := []struct {
		key  string
		want string // empty when the key is fine
	}{
		{"a", ""},
		{"A", ""},
		{"ctrl+s", ""},
		{"shift+tab", ""},
		{"f5", ""},
		{"Enter", `write "enter"`},
		{"ctrl-s", `write "ctrl+s"`},
		{"shift+y", `write "Y"`},
		{"ctrl+Y", `write "ctrl+shift+y"`},
		{"shift+ctrl+a", `write "ctrl+shift+a"`},
		{"hyper+a", "not one of"},
		{" ", "empty"},
		{"ab", "not a key"},
	}
	for _, tt := range tests {
		err := CheckKey(tt.key)
		switch {
		case tt.want == "" && err != nil:
			t.Errorf("CheckKey(%q) = %v; want nil", tt.key, err)
		case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
			t.Errorf("CheckKey(%q) = %v; want one containing %q", tt.key, err, tt.want)
		}
	}
}

// An old name is told with the new one, and an action that is gone with
// why. Neither is listed yet, so the test puts one of each in.
func TestRenamedAndRemoved(t *testing.T) {
	defer func(r map[string]Action, d map[string]string) { renamed, removed = r, d }(renamed, removed)
	renamed = map[string]Action{"duplicate": "copy"}
	removed = map[string]string{"bookmark": "it was folded into drives"}
	_, ps := Apply(Default(), map[string][]string{"duplicate": {"x"}, "bookmark": {"b"}})
	want := []string{
		`keys.bookmark: "bookmark" is no longer an action: it was folded into drives`,
		`keys.duplicate: "duplicate" was renamed to "copy"`,
	}
	if len(ps) != 2 || !ps[0].AtKey || ps[0].Message != want[0] || ps[1].Message != want[1] {
		t.Errorf("problems = %+v", ps)
	}
}

// Every old name and every name that is gone is neither an action nor the
// other, and every new name is an action.
func TestRenamedAndRemovedAreConsistent(t *testing.T) {
	m := Default()
	for old, to := range renamed {
		if _, ok := m.defs[Action(old)]; ok {
			t.Errorf("%q is both an action and an old name", old)
		}
		if _, ok := m.defs[to]; !ok {
			t.Errorf("%q was renamed to %q, which is not an action", old, to)
		}
	}
	for name := range removed {
		if _, ok := m.defs[Action(name)]; ok {
			t.Errorf("%q is both an action and removed", name)
		}
		if _, ok := renamed[name]; ok {
			t.Errorf("%q is both renamed and removed", name)
		}
	}
}

// The hints name an action by its first or last key, so the arrows come
// first and the letters last.
func TestMovingKeysKeepTheirHints(t *testing.T) {
	m := Default()
	for a, want := range map[Action][2]string{"down": {"down", "j"}, "up": {"up", "k"}} {
		ks := m.Keys(a)
		if ks[0] != want[0] || ks[len(ks)-1] != want[1] {
			t.Errorf("%s keys %v: want %s first and %s last", a, ks, want[0], want[1])
		}
	}
}
