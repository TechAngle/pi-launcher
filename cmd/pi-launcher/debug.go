package main

import (
	"net/http"
	_ "net/http/pprof" // registered on DefaultServeMux, served only when PI_PPROF is set
	"os"
)

// startProfiler serves Go's pprof handlers on $PI_PPROF (e.g. 127.0.0.1:6060)
// for diagnosing memory use. Nothing listens unless the variable is set.
func startProfiler() {
	addr := os.Getenv("PI_PPROF")
	if addr == "" {
		return
	}
	go http.ListenAndServe(addr, nil)
}
