// Command ogdefault draws the site-wide OpenGraph card, used by every page
// that isn't a post. Rerun it after changing internal/og, and commit the PNG:
//
//	go run ./cmd/ogdefault ../frontend/src/assets/og-default.png
//
// The frontend imports it, so its URL carries a content hash and apps that
// cache cards by URL fetch the new one. -title and -footer preview any card,
// e.g. a post title that might wrap.
package main

import (
	"flag"
	"fmt"
	"os"

	"anuragpradhan.dev/backend/internal/og"
)

func main() {
	title := flag.String("title", "Anurag Pradhan", "card title")
	footer := flag.String("footer", "", "card footer, e.g. \"Nov 29, 2026 · 8 min read\"")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: ogdefault [-title T] [-footer F] out.png")
		os.Exit(2)
	}

	png, err := og.Render(og.Card{Title: *title, Footer: *footer})
	if err == nil {
		err = os.WriteFile(flag.Arg(0), png, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ogdefault:", err)
		os.Exit(1)
	}
}
