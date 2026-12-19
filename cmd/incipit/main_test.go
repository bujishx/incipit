package main

import "testing"

func TestIsDevMode(t *testing.T) {
	clearEnv := func(t *testing.T) {
		t.Helper()
		t.Setenv("ETCH_DEV", "")
		t.Setenv("ETCH_DEV_CTL", "")
		t.Setenv("ETCH_DEV_STATE", "")
		t.Setenv("ETCH_DEV_HOST", "")
	}

	clearEnv(t)
	if isDevMode() {
		t.Fatal("isDevMode() = true with no env vars set")
	}

	cases := []struct {
		name string
		key  string
		val  string
		want bool
	}{
		{name: "ETCH_DEV=1", key: "ETCH_DEV", val: "1", want: true},
		{name: "ETCH_DEV=0", key: "ETCH_DEV", val: "0", want: false},
		{name: "ETCH_DEV_CTL", key: "ETCH_DEV_CTL", val: "127.0.0.1:4321", want: true},
		{name: "ETCH_DEV_STATE", key: "ETCH_DEV_STATE", val: "/tmp/state.json", want: true},
		{name: "ETCH_DEV_HOST", key: "ETCH_DEV_HOST", val: "127.0.0.1:9999", want: true},
		{name: "whitespace_only", key: "ETCH_DEV_CTL", val: "   ", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv(tc.key, tc.val)
			if got := isDevMode(); got != tc.want {
				t.Fatalf("isDevMode() with %s=%q = %v, want %v", tc.key, tc.val, got, tc.want)
			}
		})
	}
}
