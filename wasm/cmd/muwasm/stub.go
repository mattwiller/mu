//go:build !wasm

// Command muwasm is only built for wasm targets; this stub keeps `go build ./...` green on every other platform. The
// real entry point is main.go (//go:build wasm).
package main

func main() {}
