//go:build ocr

package ocr

import (
	"context"
	"os"

	"github.com/otiai10/gosseract/v2"

	"github.com/KevinBonnoron/viyu/apps/server/internal/series"
)

// New returns the reader that recognizes thumbnails with Tesseract.
func New(opts Options) series.EpisodeReader { return newReader(opts, newTesseract()) }

// Available tells whether this build can read thumbnails.
func Available() bool { return true }

// idleClients bounds the initialized clients kept between calls: as many as the analysis reads at once by
// default.
const idleClients = 2

// tesseract is the native engine. Initializing a client loads the language data, which costs far more CPU
// and memory churn than reading a thumbnail, so initialized clients are kept and reused. A client serves one
// call at a time.
//
// Tesseract learns from every image it reads. Initializing a client again with the language and the data path
// it already has loads nothing and only makes it forget what it learned (TessBaseAPI::Init), so that a reading
// never depends on the previous ones. Setting the language is how gosseract is asked for that.
type tesseract struct {
	idle chan *gosseract.Client
}

func newTesseract() *tesseract {
	kept := idleClients
	if os.Getenv(dataPathEnv) == "" {
		// Initializing again without an explicit path does load everything again, and without the engine
		// configuration: such clients serve one call.
		kept = 0
	}
	return &tesseract{idle: make(chan *gosseract.Client, kept)}
}

func (t *tesseract) recognize(ctx context.Context, normalized []byte) ([]Word, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var client *gosseract.Client
	initialized := func() {}
	select {
	case client = <-t.idle:
		if err := client.SetLanguage(language); err != nil {
			client.Close()
			return nil, ErrRecognition
		}
	default:
		var err error
		if client, initialized, err = newClient(); err != nil {
			return nil, ErrRecognition
		}
	}
	words, err := read(client, normalized)
	initialized()
	if err != nil {
		// A client whose call failed may be left in any state: it is not reused.
		client.Close()
		return nil, ErrRecognition
	}
	select {
	case t.idle <- client:
	default:
		client.Close()
	}
	return words, nil
}

const (
	language    = "eng"
	dataPathEnv = "TESSDATA_PREFIX"
)

// newClient configures a client; its first call initializes it, after which initialized removes the engine
// configuration file the initialization reads.
func newClient() (client *gosseract.Client, initialized func(), err error) {
	// The legacy English classifier handles slashed zeros in compact labels that the default LSTM
	// classifier reads as the letter O. Gosseract exposes engine selection only through an
	// initialization config file.
	engineConfig, err := os.CreateTemp("", "viyu-thumbnail-ocr-*.conf")
	if err != nil {
		return nil, nil, err
	}
	path := engineConfig.Name()
	remove := func() { _ = os.Remove(path) }
	_, err = engineConfig.WriteString("tessedit_ocr_engine_mode 0\n")
	if closeErr := engineConfig.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		remove()
		return nil, nil, err
	}
	client = gosseract.NewClient()
	client.TessdataPrefix = os.Getenv(dataPathEnv)
	for _, step := range []func() error{
		func() error { return client.SetConfigFile(path) },
		client.DisableOutput,
		func() error { return client.SetLanguage(language) },
		func() error { return client.SetPageSegMode(gosseract.PSM_SPARSE_TEXT) },
	} {
		if err := step(); err != nil {
			client.Close()
			remove()
			return nil, nil, err
		}
	}
	return client, remove, nil
}

func read(client *gosseract.Client, normalized []byte) ([]Word, error) {
	if err := client.SetImageFromBytes(normalized); err != nil {
		return nil, err
	}
	boxes, err := client.GetBoundingBoxesVerbose()
	if err != nil {
		return nil, err
	}
	words := make([]Word, len(boxes))
	for i, box := range boxes {
		words[i] = Word{Text: box.Word, Confidence: box.Confidence, Block: box.BlockNum, Paragraph: box.ParNum, Line: box.LineNum, Box: box.Box}
	}
	return words, nil
}
