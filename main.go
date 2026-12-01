package main

import (
	"os"

	"github.com/whaaaley/parity/src"
)

func main() {
	os.Exit(parity.Run(os.Args[1:], os.Stdout, os.Stderr))
}
