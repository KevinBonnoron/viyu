//go:build cgo

package ocr

import (
	"context"
	"encoding/gob"
	"io"
	"os"
	"os/exec"

	"github.com/otiai10/gosseract/v2"

	"github.com/KevinBonnoron/viyu/apps/server/internal/series"
)

// New returns the reader that recognizes thumbnails with Tesseract.
func New(opts Options) series.EpisodeReader { return newReader(opts, newTesseract()) }

// Available tells whether this build can read thumbnails.
func Available() bool { return true }

const (
	idleClients = 2
	language    = "eng"
	dataPathEnv = "TESSDATA_PREFIX"
	workerFlag  = "--viyu-ocr-worker"
)

// A Tesseract assertion aborts the process, beyond the reach of recover. Start before PocketBase opens the database.
func init() {
	if len(os.Args) == 3 && os.Args[1] == workerFlag {
		runWorker(os.Args[2])
		os.Exit(0)
	}
}

type tesseract struct {
	idle chan *worker
}

type worker struct {
	cmd     *exec.Cmd
	config  string
	in      io.WriteCloser
	images  *gob.Encoder
	results *gob.Decoder
}

func newTesseract() *tesseract {
	kept := idleClients
	if os.Getenv(dataPathEnv) == "" {
		// Initializing again without an explicit path does load everything again, and without the engine
		// configuration: such clients serve one call.
		kept = 0
	}
	return &tesseract{idle: make(chan *worker, kept)}
}

func (t *tesseract) recognize(ctx context.Context, normalized []byte) ([]Word, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var w *worker
	select {
	case w = <-t.idle:
	default:
		var err error
		w, err = startWorker()
		if err != nil {
			return nil, ErrRecognition
		}
		// The first read loads the config. Only the parent can remove it if the child aborts.
		defer os.Remove(w.config)
	}
	stop := context.AfterFunc(ctx, func() { _ = w.cmd.Process.Kill() })
	var words []Word
	err := w.images.Encode(normalized)
	if err == nil {
		err = w.results.Decode(&words)
	}
	if !stop() || err != nil {
		w.close()
		return nil, ErrRecognition
	}
	select {
	case t.idle <- w:
	default:
		w.close()
	}
	return words, nil
}

func (w *worker) close() {
	_ = w.in.Close()
	_ = w.cmd.Wait()
}

func (t *tesseract) close() {
	for len(t.idle) > 0 {
		(<-t.idle).close()
	}
}

func (r *reader) Close() error {
	if t, ok := r.engine.(*tesseract); ok {
		t.close()
	}
	return nil
}

func startWorker() (*worker, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	// The legacy English classifier handles slashed zeros in compact labels that the default LSTM
	// classifier reads as the letter O. Gosseract exposes engine selection only through an
	// initialization config file.
	engineConfig, err := os.CreateTemp("", "viyu-thumbnail-ocr-*.conf")
	if err != nil {
		return nil, err
	}
	path := engineConfig.Name()
	_, err = engineConfig.WriteString("tessedit_ocr_engine_mode 0\n")
	if closeErr := engineConfig.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	cmd := exec.Command(exe, workerFlag, path)
	cmd.Env = []string{"GORACE=atexit_sleep_ms=0"}
	for _, key := range []string{dataPathEnv, "LD_LIBRARY_PATH", "OMP_THREAD_LIMIT"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		in.Close()
		os.Remove(path)
		return nil, err
	}
	return &worker{cmd: cmd, config: path, in: in, images: gob.NewEncoder(in), results: gob.NewDecoder(out)}, nil
}

func runWorker(config string) {
	client := gosseract.NewClient()
	defer client.Close()
	client.TessdataPrefix = os.Getenv(dataPathEnv)
	if client.SetConfigFile(config) != nil || client.DisableOutput() != nil || client.SetPageSegMode(gosseract.PSM_SPARSE_TEXT) != nil {
		return
	}
	images, results := gob.NewDecoder(os.Stdin), gob.NewEncoder(os.Stdout)
	var normalized []byte
	for images.Decode(&normalized) == nil {
		// Reinitializing with the same language resets the adaptive classifier between thumbnails.
		if client.SetLanguage(language) != nil {
			return
		}
		words, err := read(client, normalized)
		if err != nil || results.Encode(words) != nil {
			return
		}
	}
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
