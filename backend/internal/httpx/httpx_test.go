package httpx

import "testing"

func TestIsUUID(t *testing.T) {
	good := []string{"0b5e7c5e-6b0e-4c11-9a43-0d2a8f6c1e11", "0B5E7C5E-6B0E-4C11-9A43-0D2A8F6C1E11"}
	bad := []string{"", "abc", "0b5e7c5e-6b0e-4c11-9a43-0d2a8f6c1e1", "0b5e7c5e6b0e4c119a430d2a8f6c1e11", "0b5e7c5e-6b0e-4c11-9a43-0d2a8f6c1e11; DROP TABLE x"}
	for _, s := range good {
		if !IsUUID(s) {
			t.Errorf("%q should be a UUID", s)
		}
	}
	for _, s := range bad {
		if IsUUID(s) {
			t.Errorf("%q should not be a UUID", s)
		}
	}
}
