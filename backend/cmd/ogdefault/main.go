// Command ogdefault draws the site-wide OpenGraph card, used by every page
// that isn't a post. Rerun it after changing internal/og, and commit the PNG:
//
//	go run ./cmd/ogdefault ../frontend/public/og-default.png
//
// -title and -subtitle preview any card, e.g. a post title that might wrap.
package main

import (
	"flag"
	"fmt"
	"os"

	"anuragpradhan.dev/backend/internal/og"
)

func main() {
	title := flag.String("title", "Anurag Pradhan", "card title")
	subtitle := flag.String("subtitle", "Engineer. Notes on backend systems, Go, and infrastructure.", "card subtitle")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: ogdefault [-title T] [-subtitle S] out.png")
		os.Exit(2)
	}

	png, err := og.Render(og.Card{Title: *title, Subtitle: *subtitle})
	if err == nil {
		err = os.WriteFile(flag.Arg(0), png, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ogdefault:", err)
		os.Exit(1)
	}
}
