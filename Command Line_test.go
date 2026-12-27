/*
File Name:  Command Line_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import "testing"

// TestProxyAddress checks the text that the command status prints for the setting Proxy: the host and port of the proxy, without the username and password.
func TestProxyAddress(t *testing.T) {
	tests := []struct {
		setting  string
		expected string
	}{
		{"", ""},
		{"socks5://127.0.0.1:1080", "127.0.0.1:1080"},
		{"socks5://proxy.example:1080", "proxy.example:1080"},
		{"socks5://[2001:db8::1]:1080", "[2001:db8::1]:1080"},
		{"socks5://user:secret@proxy.example:1080", "proxy.example:1080"},
		{"socks5://us%40er:se%3Acr%2Fet@127.0.0.1:1080", "127.0.0.1:1080"},
		{"socks5://user:secret@%zz:1080", ""},
	}

	for _, test := range tests {
		if address := proxyAddress(test.setting); address != test.expected {
			t.Errorf("%q: address %q, expected %q", test.setting, address, test.expected)
		}
	}
}
