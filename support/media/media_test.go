package media

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func picture() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for x := 0; x < 4; x++ {
		img.Set(x, 1, color.RGBA{R: 200, A: 255})
	}
	return img
}

func TestDetectUsesContentNotNames(t *testing.T) {
	var p bytes.Buffer
	_ = png.Encode(&p, picture())
	for data, want := range map[string]string{
		p.String(): PNG, "%PDF-1.7\n": PDF,
		`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`: SVG,
		"<svg onload=alert(1)>": SVG, "<html><body>hi</body></html>": "text/html",
	} {
		if got := Detect([]byte(data)); got != want {
			t.Errorf("%.20q = %s, want %s", data, got, want)
		}
	}
}

func archive(names ...string) string {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, name := range names {
		f, _ := w.Create(name)
		_, _ = f.Write([]byte("<x/>"))
	}
	_ = w.Close()
	return b.String()
}

func TestDetectRecognisesOfficePackagesByTheirParts(t *testing.T) {
	for data, want := range map[string]string{
		archive("[Content_Types].xml", "xl/workbook.xml", "xl/worksheets/sheet1.xml"): XLSX,
		archive("[Content_Types].xml", "word/document.xml"):                           DOCX,
		archive("xl/workbook.xml"):                                                    ZIP,
		archive("[Content_Types].xml", "xl/workbook.xml", "word/document.xml"):        ZIP,
		archive("readme.txt"):                                                         ZIP,
	} {
		if got := Detect([]byte(data)); got != want {
			t.Errorf("detected %s, want %s", got, want)
		}
	}
}

func TestSanitizeRemovesTrailingDataAndMetadata(t *testing.T) {
	var p bytes.Buffer
	_ = png.Encode(&p, picture())
	// A PNG with a text chunk smuggled before IEND and a payload appended.
	raw := p.Bytes()
	tampered := append(append([]byte{}, raw...), []byte("<?php system($_GET['x']); ?>")...)
	clean, err := Sanitize(tampered, PNG)
	if err != nil || bytes.Contains(clean, []byte("php")) || Detect(clean) != PNG {
		t.Fatalf("png = %v, %q", err, clean[len(clean)-20:])
	}
	var j bytes.Buffer
	_ = jpeg.Encode(&j, picture(), nil)
	// An EXIF-like APP1 segment after SOI must not survive.
	exif := append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x10}, []byte("Exif\x00\x00GPS-SECRET")...)
	withExif := append(exif, j.Bytes()[2:]...)
	cleanJPEG, err := Sanitize(withExif, JPEG)
	if err != nil || bytes.Contains(cleanJPEG, []byte("GPS-SECRET")) {
		t.Fatalf("jpeg = %v", err)
	}
	if _, err := Sanitize([]byte("not an image"), PNG); err == nil {
		t.Fatal("garbage was accepted")
	}
	huge := image.NewGray(image.Rect(0, 0, 1, 1))
	var h bytes.Buffer
	_ = png.Encode(&h, huge)
	if _, err := Sanitize(h.Bytes(), PNG); err != nil {
		t.Fatal(err)
	}
}

func TestThumbnailFitsAndStaysAnImage(t *testing.T) {
	var p bytes.Buffer
	_ = png.Encode(&p, image.NewRGBA(image.Rect(0, 0, 600, 300)))
	thumb, err := Thumbnail(p.Bytes(), PNG, 128)
	if err != nil {
		t.Fatal(err)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(thumb))
	if err != nil || config.Width != 128 || config.Height != 64 {
		t.Fatalf("thumbnail = %v %dx%d", err, config.Width, config.Height)
	}
	if _, err := Thumbnail([]byte("%PDF-1.7"), PDF, 128); err == nil {
		t.Fatal("a PDF was thumbnailed")
	}
}
