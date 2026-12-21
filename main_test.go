package main

import "testing"

func TestDisplayAddr(t *testing.T) {
	tests := []struct {
		addr string
		want string
	}{
		{addr: ":8080", want: "localhost:8080"},
		{addr: "127.0.0.1:18080", want: "127.0.0.1:18080"},
		{addr: "0.0.0.0:18080", want: "0.0.0.0:18080"},
		{addr: "[::]:8080", want: "[::]:8080"},
		{addr: "invalid", want: "invalid"},
	}
	for _, tt := range tests {
		if got := displayAddr(tt.addr); got != tt.want {
			t.Errorf("displayAddr(%q) = %q, want %q", tt.addr, got, tt.want)
		}
	}
}
