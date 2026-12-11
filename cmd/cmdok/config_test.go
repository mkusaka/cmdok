package main

import "testing"

func TestUnlessArgs(t *testing.T) {
	r := Rule{Command: "dotnet", ArgsPrefix: []string{"test"}, UnlessArgs: []string{"--filter"}}
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"test"}, true},
		{[]string{"test", "--no-build"}, true},
		{[]string{"test", "--filter", "Foo"}, false},
		{[]string{"test", "--filter=Foo"}, false},
		{[]string{"test", "--filterx"}, true},
		{[]string{"build", "--filter", "Foo"}, false},
	} {
		if got := r.matches("dotnet", c.args, ""); got != c.want {
			t.Errorf("%v: got %v, want %v", c.args, got, c.want)
		}
	}
}
