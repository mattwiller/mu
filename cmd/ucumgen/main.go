//go:build ucumgen

// Command ucumgen regenerates tables_gen.go from the embedded ucum-essence.xml. It compiles only under the ucumgen tag
// and is driven by the //go:generate directive in ucum.go:
//
//	go generate ./...
package main

import (
	"flag"
	"log"
	"os"

	"github.com/mattwiller/mu"
)

func main() {
	out := flag.String("o", "tables_gen.go", "output file")
	flag.Parse()
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err := mu.Generate(f); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
