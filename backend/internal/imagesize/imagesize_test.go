package imagesize

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestSize(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, ext string
		data      []byte
		w, h      int
		ok        bool
	}{
		{"png", ".png", pngBytes.Bytes(), 3, 2, true},
		{"svg viewBox only", ".svg", []byte(`<?xml version="1.0"?><!-- c --><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 680 220"/>`), 680, 220, true},
		{"svg width/height win", ".SVG", []byte(`<svg width="40px" height="20" viewBox="0 0 680 220"></svg>`), 40, 20, true},
		{"svg percent falls back to viewBox", ".svg", []byte(`<svg width="100%" height="100%" viewBox="0,0,10,5"></svg>`), 10, 5, true},
		{"svg without size", ".svg", []byte(`<svg></svg>`), 0, 0, false},
		{"not an svg", ".svg", []byte(`<html></html>`), 0, 0, false},
		{"garbage", ".png", []byte("v1"), 0, 0, false},
	}
	for _, c := range cases {
		w, h, ok := Size(c.data, c.ext)
		if w != c.w || h != c.h || ok != c.ok {
			t.Errorf("%s: got %d×%d ok=%v, want %d×%d ok=%v", c.name, w, h, ok, c.w, c.h, c.ok)
		}
	}
}
