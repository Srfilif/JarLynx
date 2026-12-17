package platform

import "testing"

func TestGetEnvRateLimit(t *testing.T) {
	tests := []struct {
		name string
		env  string // "" = sin definir
		set  bool
		want int
	}{
		{"formato con ventana", "10/minute", true, 10},
		{"entero plano", "25", true, 25},
		{"con espacios", " 7/minute", true, 7},
		{"sin definir usa defecto", "", false, 42},
		{"vacío usa defecto", "", true, 42},
		{"no numérico usa defecto", "abc", true, 42},
		{"cero usa defecto", "0/minute", true, 42},
		{"negativo usa defecto", "-5/minute", true, 42},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.set {
				t.Setenv("TEST_RATE_LIMIT", tc.env)
			}
			if got := getEnvRateLimit("TEST_RATE_LIMIT", 42); got != tc.want {
				t.Errorf("getEnvRateLimit(%q) = %d, want %d", tc.env, got, tc.want)
			}
		})
	}
}
