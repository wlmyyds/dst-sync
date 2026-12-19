package main

import (
	"dst-sync/internal/ui"
	"os"
	"strings"
)

func main() {
	path := ""
	if len(os.Args) == 2 && strings.HasSuffix(strings.ToLower(os.Args[1]), ".json") {
		path = os.Args[1]
	}
	ui.Run(path)
}
