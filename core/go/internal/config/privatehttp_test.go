package config

import "testing"

func TestPrivateHTTP(t *testing.T) {
	for u, want := range map[string]bool{
		"http://qwen-lokal:8080/v1":   true,
		"http://localhost:11434/v1":   true,
		"http://127.0.0.1:8000/v1":    true,
		"http://10.0.0.5/v1":          true,
		"http://192.168.1.20:8080/v1": true,
		"http://api.example.com/v1":   false,
		"http://8.8.8.8/v1":           false,
		"https://qwen-lokal/v1":       false,
		"http://u:p@qwen-lokal/v1":    false,
		"ftp://qwen-lokal/v1":         false,
	} {
		if got := PrivateHTTP(u); got != want {
			t.Errorf("PrivateHTTP(%q) = %v, want %v", u, got, want)
		}
	}
}
