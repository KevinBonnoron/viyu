// Package profiling serves the Go runtime profiles (net/http/pprof) on an address of their own when
// VIYU_PPROF_ADDR is set. It is off by default: the profiles expose the internals of the process and are
// served without authentication, so the address must stay private (loopback, or a port that is not
// published).
package profiling

import (
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"runtime"
	"runtime/debug"
	"time"
)

// AddrEnv names the variable that holds the address the profiles are served on, such as 127.0.0.1:6060.
const AddrEnv = "VIYU_PPROF_ADDR"

// Start serves the profiles on the address of VIYU_PPROF_ADDR, in the background, and returns the address
// it listens on; it does nothing and returns "" when the variable is unset.
func Start() (string, error) {
	addr := os.Getenv(AddrEnv)
	if addr == "" {
		return "", nil
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return "", fmt.Errorf("profiling: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(os.Stderr, "profiling:", err)
		}
	}()
	return listener.Addr().String(), nil
}

// Limits describes the CPU and memory limits the Go runtime works with: GOMAXPROCS (the CPU quota of the
// container by default) and the soft memory limit GOMEMLIMIT sets, both read by the runtime itself.
func Limits() string {
	memory := "none"
	if limit := debug.SetMemoryLimit(-1); limit != math.MaxInt64 {
		memory = fmt.Sprintf("%d MiB", limit>>20)
	}
	return fmt.Sprintf("GOMAXPROCS=%d GOMEMLIMIT=%s", runtime.GOMAXPROCS(0), memory)
}
