//go:build cgo

package ocr

import (
	"context"
	"reflect"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/gofont/gosmallcaps"
)

func TestTesseractWorkerCrashDoesNotStopRecognition(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	engine := newTesseract()
	t.Cleanup(engine.close)
	engine.idle = make(chan *worker, 1)
	r := newReader(Options{}, engine)
	if episode, err := r.recognize(ctx, textPNG(t, "EP07")); err != nil || episode != 7 {
		t.Fatalf("initial episode=%d error=%v", episode, err)
	}
	w := <-engine.idle
	engine.idle <- w
	if err := w.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.recognize(ctx, textPNG(t, "EP08")); err != ErrRecognition {
		t.Fatalf("lost worker returned %v", err)
	}
	if episode, err := r.recognize(ctx, textPNG(t, "EP07")); err != nil || episode != 7 {
		t.Fatalf("replacement worker episode=%d error=%v", episode, err)
	}
}

// This is an actual native engine test, not a recognition mock: the image is drawn, validated, re-encoded
// and read by Tesseract. Only the HTTP boundary is replaced, so the test needs no network.
func TestTesseractReadsDrawnEpisodeLabels(t *testing.T) {
	t.Parallel()
	if !Available() {
		t.Fatal("a server with CGO must offer thumbnail recognition")
	}
	engine := newTesseract()
	t.Cleanup(engine.close)
	r := newReader(Options{}, engine)
	punctuation, err := r.recognize(t.Context(), textPNG(t, "???  I"))
	if err != nil || punctuation != 0 {
		t.Fatalf("punctuation produced episode=%d error=%v", punctuation, err)
	}
	episode, err := r.recognize(t.Context(), textPNG(t, "EP07"))
	if err != nil || episode != 7 {
		t.Fatalf("slashed zero in EP07: result=%d error=%v", episode, err)
	}
	blank, err := r.recognize(context.Background(), textPNG(t, ""))
	if err != nil || blank != 0 {
		t.Fatalf("blank image manufactured an episode: %d %v", blank, err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.recognize(cancelled, textPNG(t, "EP07")); err == nil {
		t.Fatal("cancelled recognition succeeded")
	}
	if New(Options{}) == nil {
		t.Fatal("New returned no reader")
	}
}

// A reused client must read every image exactly as a fresh one does (words, confidences and boxes), whatever
// it read before: Tesseract's adaptive classifier learns from each image, other typefaces included.
func TestTesseractReusedClientsReadLikeFreshOnes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	reused := newTesseract()
	t.Cleanup(reused.close)
	if cap(reused.idle) == 0 {
		t.Skip(dataPathEnv + " is not set: clients are not reused")
	}
	for _, label := range []string{"EP07", "???  I", "", "EPISODE 12", "S01E08", "EP45"} {
		for name, ttf := range map[string][]byte{"bold": gobold.TTF, "italic": goitalic.TTF, "mono": gomono.TTF, "regular": goregular.TTF, "smallcaps": gosmallcaps.TTF} {
			image, _, _, err := normalize(ctx, fontPNG(t, ttf, label))
			if err != nil {
				t.Fatal(err)
			}
			engine := newTesseract()
			fresh, freshErr := engine.recognize(ctx, image)
			engine.close()
			got, err := reused.recognize(ctx, image)
			if err != nil || freshErr != nil {
				t.Fatalf("%s %q: %v %v", name, label, err, freshErr)
			}
			if !reflect.DeepEqual(got, fresh) {
				t.Errorf("%s %q: the reused client read %+v, a fresh one %+v", name, label, got, fresh)
			}
		}
	}
	if idle := len(reused.idle); idle != 1 {
		t.Fatalf("sequential reads kept %d clients, want 1", idle)
	}
}

func BenchmarkTesseract(b *testing.B) {
	ctx := context.Background()
	image, _, _, err := normalize(ctx, textPNG(b, "EP07"))
	if err != nil {
		b.Fatal(err)
	}
	for name, reuse := range map[string]bool{"fresh": false, "reused": true} {
		b.Run(name, func(b *testing.B) {
			engine := newTesseract()
			b.Cleanup(engine.close)
			if reuse && cap(engine.idle) == 0 {
				b.Skip(dataPathEnv + " is not set: clients are not reused")
			}
			for b.Loop() {
				if _, err := engine.recognize(ctx, image); err != nil {
					b.Fatal(err)
				}
				if !reuse {
					engine.close()
				}
			}
		})
	}
}
