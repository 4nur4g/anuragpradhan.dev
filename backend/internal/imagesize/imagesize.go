// Package imagesize reads an image's intrinsic pixel size without decoding
// the whole image. The publisher records it so the page can reserve the
// image's space before it loads, instead of jumping when it arrives.
package imagesize

import (
	"bytes"
	"encoding/xml"
	"image"
	"math"
	"strconv"
	"strings"

	_ "image/gif"  // register decoders for image.DecodeConfig
	_ "image/jpeg" //
	_ "image/png"  //

	_ "golang.org/x/image/webp" //
)

// Size returns the width and height of a PNG, JPEG, GIF, WebP or SVG. ext is
// the file extension, including the dot. ok is false when the size can't be
// determined; callers should then simply omit it.
func Size(data []byte, ext string) (w, h int, ok bool) {
	if strings.EqualFold(ext, ".svg") {
		return svgSize(data)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}

// svgSize reads the root element only: explicit width and height when both
// are plain or px numbers, otherwise the viewBox's width and height.
func svgSize(data []byte) (int, int, bool) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			return 0, 0, false
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if el.Name.Local != "svg" {
			return 0, 0, false
		}
		var width, height, viewBox string
		for _, a := range el.Attr {
			switch a.Name.Local {
			case "width":
				width = a.Value
			case "height":
				height = a.Value
			case "viewBox":
				viewBox = a.Value
			}
		}
		if w, h := pixels(width), pixels(height); w > 0 && h > 0 {
			return w, h, true
		}
		f := strings.Fields(strings.ReplaceAll(viewBox, ",", " "))
		if len(f) == 4 {
			if w, h := pixels(f[2]), pixels(f[3]); w > 0 && h > 0 {
				return w, h, true
			}
		}
		return 0, 0, false
	}
}

// pixels parses "680", "680.5" or "680px"; anything else (%, em, …) is 0.
func pixels(s string) int {
	s = strings.TrimSuffix(strings.TrimSpace(s), "px")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 || math.IsInf(v, 0) {
		return 0
	}
	return int(math.Round(v))
}
