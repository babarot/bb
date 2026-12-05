package near

import "testing"

func TestClosest(t *testing.T) {
	names := []string{"position", "command", "migemo_dict", "dark", "light", "level", "search"}
	tests := []struct {
		s, want string
		ok      bool
	}{
		{"positon", "position", true},
		{"comand", "command", true},
		{"migemo_dic", "migemo_dict", true},
		{"lihgt", "light", true},
		{"serach", "search", true},
		{"newest", "", false},
		{"x", "", false},
		{"level", "", false},
	}
	for _, tt := range tests {
		got, ok := Closest(tt.s, names)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Closest(%q) = %q, %v; want %q, %v", tt.s, got, ok, tt.want, tt.ok)
		}
	}
}
