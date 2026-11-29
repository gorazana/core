// Package media detects uploaded content types and re-encodes images so
// that embedded metadata (EXIF, comments, profiles) and trailing data are
// removed (SEC-017).
package media

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"runtime"
	"strings"
)

const (
	PNG  = "image/png"
	JPEG = "image/jpeg"
	GIF  = "image/gif"
	SVG  = "image/svg+xml"
	PDF  = "application/pdf"
	ZIP  = "application/zip"
	// Office Open XML packages are ZIP archives recognised by their parts.
	XLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	DOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
)

var ErrImage = errors.New("the image could not be read")

// ErrImageTooLarge rejects an image whose decoding would exceed the
// processing budget: a canvas above MaxPixels, or a GIF with more than
// MaxGIFFrames frames or more than MaxGIFPixels decoded pixels in total
// (SEC-020). It wraps ErrImage.
var ErrImageTooLarge = fmt.Errorf("%w: the image exceeds the processing budget", ErrImage)

// MaxPixels bounds decoded images (about 40 megapixels).
const MaxPixels = 40_000_000

// GIF animation budget (SEC-020). gif.DecodeAll keeps every frame in memory
// (one byte per frame pixel) before re-encoding, so the frame canvas bound
// alone does not bound memory: a small, highly compressible file can hold
// many full-canvas frames. The block structure is therefore scanned before
// decoding and a file is refused when it has more than MaxGIFFrames frames
// or when the frames' areas add up to more than MaxGIFPixels, which is the
// single-canvas limit: an animation may cost no more decoded memory than
// the largest permitted still image.
const (
	MaxGIFFrames = 300
	MaxGIFPixels = MaxPixels
)

// Detect returns the media type from content, never from a name or a
// client header. SVG (XML whose root is svg) is recognised so that it can
// be refused or served only as an attachment.
func Detect(data []byte) string {
	kind := http.DetectContentType(data)
	if i := strings.IndexByte(kind, ';'); i >= 0 {
		kind = kind[:i]
	}
	if kind == ZIP {
		return office(data)
	}
	if kind == "text/xml" || kind == "text/plain" || kind == "text/html" {
		head := strings.ToLower(string(data[:min(len(data), 1024)]))
		if strings.Contains(head, "<svg") {
			return SVG
		}
	}
	return kind
}

// office names a ZIP archive that is an Office Open XML workbook or
// document by its content types part and main folder; any other archive
// (or one that cannot be read) stays a ZIP.
func office(data []byte) string {
	return officeReader(bytes.NewReader(data), int64(len(data)))
}

// DetectReaderAt detects content using a bounded prefix and ZIP directory.
func DetectReaderAt(r io.ReaderAt, size int64) (string, error) {
	if size <= 0 {
		return "", io.ErrUnexpectedEOF
	}
	head := make([]byte, min(size, 1024))
	if _, err := r.ReadAt(head, 0); err != nil {
		return "", err
	}
	kind := Detect(head)
	if kind == ZIP {
		kind = officeReader(r, size)
	}
	return kind, nil
}

func officeReader(r io.ReaderAt, size int64) string {
	archive, err := zip.NewReader(r, size)
	if err != nil {
		return ZIP
	}
	types, sheet, document := false, false, false
	for _, f := range archive.File {
		switch {
		case f.Name == "[Content_Types].xml":
			types = true
		case f.Name == "xl/workbook.xml":
			sheet = true
		case f.Name == "word/document.xml":
			document = true
		}
	}
	switch {
	case types && sheet && !document:
		return XLSX
	case types && document && !sheet:
		return DOCX
	}
	return ZIP
}

// IsImage reports whether Sanitize re-encodes the type.
func IsImage(kind string) bool { return kind == PNG || kind == JPEG || kind == GIF }

// Sanitize decodes and re-encodes a PNG, JPEG or GIF, keeping only pixels
// (and GIF frame timing). The result has the same media type.
func Sanitize(data []byte, kind string) ([]byte, error) {
	if err := admit(data, kind); err != nil {
		return nil, err
	}
	release := acquire()
	defer release()
	var out bytes.Buffer
	switch kind {
	case PNG:
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, ErrImage
		}
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, img)
		if err != nil {
			return nil, err
		}
	case JPEG:
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, ErrImage
		}
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 90}); err != nil {
			return nil, err
		}
	case GIF:
		anim, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil || len(anim.Image) == 0 {
			return nil, ErrImage
		}
		clean := &gif.GIF{Image: anim.Image, Delay: anim.Delay, Disposal: anim.Disposal, LoopCount: anim.LoopCount, Config: anim.Config, BackgroundIndex: anim.BackgroundIndex}
		if err := gif.EncodeAll(&out, clean); err != nil {
			return nil, err
		}
	default:
		return nil, ErrImage
	}
	return out.Bytes(), nil
}

// Thumbnail decodes a PNG, JPEG or GIF (bounded by MaxPixels) and returns a
// PNG that fits within max×max pixels, scaled by averaging blocks of pixels.
func Thumbnail(data []byte, kind string, max int) ([]byte, error) {
	if !IsImage(kind) || max < 1 {
		return nil, ErrImage
	}
	if err := admit(data, kind); err != nil {
		return nil, err
	}
	release := acquire()
	defer release()
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrImage
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	scale := float64(max) / float64(maxInt(w, h))
	if scale > 1 {
		scale = 1
	}
	tw, th := maxInt(1, int(float64(w)*scale)), maxInt(1, int(float64(h)*scale))
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	for y := 0; y < th; y++ {
		y0, y1 := b.Min.Y+y*h/th, b.Min.Y+maxInt((y+1)*h/th, y*h/th+1)
		for x := 0; x < tw; x++ {
			x0, x1 := b.Min.X+x*w/tw, b.Min.X+maxInt((x+1)*w/tw, x*w/tw+1)
			var r, g, bl, a, n uint64
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					cr, cg, cb, ca := src.At(xx, yy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			dst.Set(x, y, color.RGBA64{R: uint16(r / n), G: uint16(g / n), B: uint16(bl / n), A: uint16(a / n)})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// admit checks, without decoding pixels, that an image of the type fits
// the canvas bound and, for a GIF, the animation budget.
func admit(data []byte, kind string) error {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return ErrImage
	}
	if config.Width*config.Height > MaxPixels {
		return ErrImageTooLarge
	}
	if kind == GIF || format == "gif" {
		return gifBudget(data, MaxGIFFrames, MaxGIFPixels)
	}
	return nil
}

// transformations bounds how many images are decoded and re-encoded at
// once, so that concurrent uploads cannot multiply the per-image memory
// bound without limit (SEC-020 defence in depth). Callers wait for a slot.
var transformations = make(chan struct{}, min(max(runtime.GOMAXPROCS(0), 1), 4))

func acquire() func() {
	slots := transformations
	slots <- struct{}{}
	return func() { <-slots }
}

// gifBudget walks a GIF's block structure without decompressing image data
// and refuses files with more than frames frames or whose frame areas add
// up to more than pixels. The walk mirrors image/gif's reader block by block
// (header, colour tables, the fixed header each extension label is read
// with, image descriptors and data sub-blocks up to the trailer), so both
// agree on where every block starts and the decoder cannot reach a frame
// the scan did not count; anything it cannot follow is refused as
// unreadable. Keep extension() in step with image/gif's readExtension: a
// mismatch is a budget bypass (see TestGIFBudgetFollowsApplicationHeaderSize).
func gifBudget(data []byte, frames int, pixels int64) error {
	r := gifScan{data: data}
	header := r.take(13)
	if header == nil || (string(header[:6]) != "GIF87a" && string(header[:6]) != "GIF89a") {
		return ErrImage
	}
	width, height := int(header[6])|int(header[7])<<8, int(header[8])|int(header[9])<<8
	if header[10]&0x80 != 0 && r.take(3<<(1+header[10]&7)) == nil {
		return ErrImage
	}
	count, total := 0, int64(0)
	for {
		block, ok := r.byte()
		if !ok {
			return ErrImage
		}
		switch block {
		case 0x21: // extension
			if !r.extension() {
				return ErrImage
			}
		case 0x2C: // image descriptor
			d := r.take(9)
			if d == nil {
				return ErrImage
			}
			left, top := int(d[0])|int(d[1])<<8, int(d[2])|int(d[3])<<8
			w, h := int(d[4])|int(d[5])<<8, int(d[6])|int(d[7])<<8
			if left+w > width || top+h > height {
				return ErrImage
			}
			count++
			total += int64(w) * int64(h)
			if count > frames || total > pixels {
				return ErrImageTooLarge
			}
			if d[8]&0x80 != 0 && r.take(3<<(1+d[8]&7)) == nil {
				return ErrImage
			}
			if lit, ok := r.byte(); !ok || lit < 2 || lit > 8 || !r.subBlocks() {
				return ErrImage
			}
		case 0x3B: // trailer
			if count == 0 {
				return ErrImage
			}
			return nil
		default:
			return ErrImage
		}
	}
}

type gifScan struct {
	data []byte
	at   int
}

func (r *gifScan) take(n int) []byte {
	if n < 0 || len(r.data)-r.at < n {
		return nil
	}
	b := r.data[r.at : r.at+n]
	r.at += n
	return b
}

func (r *gifScan) byte() (byte, bool) {
	b := r.take(1)
	if b == nil {
		return 0, false
	}
	return b[0], true
}

// subBlocks skips data sub-blocks up to and including the zero terminator.
func (r *gifScan) subBlocks() bool {
	for {
		n, ok := r.byte()
		if !ok {
			return false
		}
		if n == 0 {
			return true
		}
		if r.take(int(n)) == nil {
			return false
		}
	}
}

// extension skips one extension the way image/gif reads it, accepting only
// the labels and fixed sizes that decoder accepts.
func (r *gifScan) extension() bool {
	label, ok := r.byte()
	if !ok {
		return false
	}
	switch label {
	case 0xF9: // graphic control: size 4, four bytes, terminator
		b := r.take(6)
		return b != nil && b[0] == 4 && b[5] == 0
	case 0x01: // plain text: image/gif reads a fixed 13-byte header
		b := r.take(13)
		return b != nil && b[0] == 12 && r.subBlocks()
	case 0xFE: // comment: data sub-blocks only
		return r.subBlocks()
	case 0xFF: // application: image/gif reads a size byte n, then n header
		// bytes (n may be 0 or any value, not only 11), then sub-blocks. A
		// size of 0 must not be read as the sub-block terminator, or the
		// scan and the decoder disagree on where the next block starts.
		n, ok := r.byte()
		return ok && r.take(int(n)) != nil && r.subBlocks()
	}
	return false
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
