package cli

import (
	"reflect"
	"testing"
)

func TestReorderFlowArgsAfterVerb(t *testing.T) {
	prog := "/bin/choreo"
	args := func(a ...string) []string {
		return append([]string{prog}, a...)
	}

	tests := []struct {
		in   []string
		want []string
	}{
		{
			in:   args("test", "a.yaml", "--platform", "ios"),
			want: args("test", "--platform", "ios", "a.yaml"),
		},
		{
			in:   args("test", "a.yaml", "-p", "ios"),
			want: args("test", "-p", "ios", "a.yaml"),
		},
		{
			in:   args("release.yaml", "--platform", "android"),
			want: args("--platform", "android", "release.yaml"),
		},
		{
			in:   args("test", "--platform", "ios", "flow.yaml"),
			want: args("test", "--platform", "ios", "flow.yaml"),
		},
		{
			in:   args("wda", "version"),
			want: args("wda", "version"),
		},
		{
			in:   args("version"),
			want: args("version"),
		},
		{
			in:   args("studio", "--no-open", "--addr", ":9080"),
			want: args("studio", "--no-open", "--addr", ":9080"),
		},
		{
			in:   args("test", "a.yaml", "-e", "K=v", "--platform", "ios"),
			want: args("test", "-e", "K=v", "--platform", "ios", "a.yaml"),
		},
	}
	for _, tt := range tests {
		got := reorderFlowArgsAfterVerb(tt.in)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%v\ngot:  %#v\nwant: %#v", tt.in, got, tt.want)
		}
	}
}
