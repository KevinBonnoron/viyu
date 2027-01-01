//go:build !cgo

package ocr

import "testing"

func TestWithoutTheEngineRecognitionIsUnavailable(t *testing.T) {
	t.Parallel()
	if Available() || New(Options{}) != nil {
		t.Fatal("a server without CGO must not offer thumbnail recognition")
	}
}
