//go:build !ucumgen

// Command ucumgen is only built with the ucumgen tag (see the //go:generate directive in ucum.go); this stub keeps `go
// build ./...` green without it. The real entry point is main.go (//go:build ucumgen).
package main

func main() {}
