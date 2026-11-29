package media

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"runtime"
	"testing"
	"time"
)

// animation encodes a synthetic GIF of n frames of w×h pixels.
func animation(t *testing.T, n, w, h int) []byte {
	t.Helper()
	palette := color.Palette{color.Black, color.White}
	anim := &gif.GIF{}
	for i := 0; i < n; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, w, h), palette)
		frame.SetColorIndex(i%w, 0, 1)
		anim.Image = append(anim.Image, frame)
		anim.Delay = append(anim.Delay, 5)
	}
	var out bytes.Buffer
	if err := gif.EncodeAll(&out, anim); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// claimed builds a GIF whose image descriptors declare frames×(w×h) pixels
// but carry no real image data: decoding it would first allocate each
// frame, so a rejection that allocates almost nothing happened before any
// frame was decoded.
func claimed(frames, w, h int) []byte {
	b := []byte("GIF89a")
	b = append(b, byte(w), byte(w>>8), byte(h), byte(h>>8), 0x80, 0, 0) // 2-colour global table
	b = append(b, 0, 0, 0, 255, 255, 255)
	for i := 0; i < frames; i++ {
		b = append(b, 0x21, 0xF9, 4, 0, 5, 0, 0, 0) // graphic control
		b = append(b, 0x2C, 0, 0, 0, 0, byte(w), byte(w>>8), byte(h), byte(h>>8), 0)
		b = append(b, 2, 1, 0, 0) // LZW width, one data byte, terminator
	}
	return append(b, 0x3B)
}

func TestGIFBudgetRejectsOverBudgetAnimationsBeforeDecoding(t *testing.T) {
	// Low test budget: ten 10×10 frames are each valid but 1,000 pixels
	// together exceed a 250-pixel budget, and 4 frames exceed a 3-frame cap.
	data := animation(t, 10, 10, 10)
	if err := gifBudget(data, 300, 250); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("pixel budget = %v", err)
	}
	if err := gifBudget(data, 3, 1_000_000); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("frame budget = %v", err)
	}
	if err := gifBudget(data, 10, 1_000); err != nil {
		t.Fatalf("exactly at budget = %v", err)
	}

	// Real limits: more than MaxGIFFrames tiny frames.
	if _, err := Sanitize(animation(t, MaxGIFFrames+1, 1, 1), GIF); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("%d frames = %v", MaxGIFFrames+1, err)
	}
	// Real limits: three 4000×4000 frames are each within MaxPixels but
	// 48 million pixels together exceed MaxGIFPixels. The file is a few
	// hundred bytes; decoding even its first frame would allocate 16 MB.
	big := claimed(3, 4000, 4000)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, err := Sanitize(big, GIF)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, ErrImageTooLarge) || !errors.Is(err, ErrImage) {
		t.Fatalf("aggregate pixels = %v", err)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Fatalf("rejection allocated %d bytes: frames were decoded", grew)
	}
	if _, err := Thumbnail(big, GIF, 64); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("thumbnail = %v", err)
	}
	// Within budget, the claimed structure passes the scan and then fails
	// decoding as an ordinary unreadable image.
	if _, err := Sanitize(claimed(2, 4000, 4000), GIF); err == nil || errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("in-budget malformed = %v", err)
	}
}

func TestGIFBudgetKeepsValidAnimations(t *testing.T) {
	clean, err := Sanitize(animation(t, 12, 64, 48), GIF)
	if err != nil {
		t.Fatal(err)
	}
	anim, err := gif.DecodeAll(bytes.NewReader(clean))
	if err != nil || len(anim.Image) != 12 || anim.Delay[3] != 5 {
		t.Fatalf("round trip = %v, %d frames", err, len(anim.Image))
	}
	if _, err := Sanitize(animation(t, MaxGIFFrames, 1, 1), GIF); err != nil {
		t.Fatalf("%d frames = %v", MaxGIFFrames, err)
	}
	if _, err := Thumbnail(clean, GIF, 16); err != nil {
		t.Fatal(err)
	}
}

func TestGIFBudgetRefusesStructureItCannotFollow(t *testing.T) {
	valid := animation(t, 2, 4, 4)
	for name, data := range map[string][]byte{
		"truncated":     valid[:len(valid)-6],
		"no trailer":    valid[:len(valid)-1],
		"unknown block": append(append([]byte{}, valid[:len(valid)-1]...), 0x99),
		// A plain-text extension whose size byte disagrees with the fixed
		// 13 bytes image/gif reads could desynchronise a naive scan.
		"text size":     append(append([]byte{}, valid[:len(valid)-1]...), 0x21, 0x01, 0, 0x3B, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x3B),
		"control size":  append(append([]byte{}, valid[:len(valid)-1]...), 0x21, 0xF9, 0, 0x3B),
		"frame outside": claimedOutside(),
		"no frames":     []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00\x3B"),
		"unknown label": append(append([]byte{}, valid[:len(valid)-1]...), 0x21, 0x42, 0, 0x3B),
		"bad lzw width": []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff\x2C\x00\x00\x00\x00\x01\x00\x01\x00\x00\x09\x00\x3B"),
		"wrong version": append([]byte("GIF90a"), valid[6:]...),
	} {
		if err := gifBudget(data, MaxGIFFrames, MaxGIFPixels); !errors.Is(err, ErrImage) || errors.Is(err, ErrImageTooLarge) {
			t.Errorf("%s = %v", name, err)
		}
		if _, err := Sanitize(data, GIF); err == nil {
			t.Errorf("%s was sanitized", name)
		}
	}
}

func claimedOutside() []byte {
	b := claimed(1, 4, 4)
	b[len(b)-10] = 8 // the frame's width becomes 8 on a 4-pixel-wide canvas
	return b
}

func TestImageTransformationsAreBounded(t *testing.T) {
	saved := transformations
	transformations = make(chan struct{}, 1)
	defer func() { transformations = saved }()
	data := animation(t, 2, 4, 4)
	release := acquire()
	done := make(chan error, 1)
	go func() {
		_, err := Sanitize(data, GIF)
		done <- err
	}()
	select {
	case <-done:
		t.Fatal("a transformation ran while every slot was taken")
	case <-time.After(100 * time.Millisecond):
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if cap(saved) < 1 || cap(saved) > 4 {
		t.Fatalf("slots = %d", cap(saved))
	}
}

// TestGIFBudgetFollowsApplicationHeaderSize is the SEC-020 bypass regression:
// image/gif reads an application extension as a size byte, that many header
// bytes, then data sub-blocks. With size 0 (21 FF 00) the next byte, here
// 0x3B, is a sub-block length to image/gif, not the trailer. A scan that
// took the 00 as the terminator would stop at that 3B and accept a file
// whose hidden 4000×4000 frames the decoder then allocates.
func TestGIFBudgetFollowsApplicationHeaderSize(t *testing.T) {
	visible := claimed(1, 1, 1)
	visible = visible[:len(visible)-1] // drop the trailer
	// Canvas must admit the hidden frames: rewrite the logical screen.
	visible[6], visible[7], visible[8], visible[9] = byte(4000&0xff), byte(4000>>8), byte(4000&0xff), byte(4000>>8)
	b := append([]byte{}, visible...)
	b = append(b, 0x21, 0xFF, 0x00, 0x3B)
	b = append(b, make([]byte, 59)...)
	for i := range b[len(b)-59:] {
		b[len(b)-59+i] = 'x'
	}
	b = append(b, 0x00)
	hidden := claimed(20, 4000, 4000)
	b = append(b, hidden[13+6:]...) // frames and trailer, without header and table

	if err := gifBudget(b, MaxGIFFrames, MaxGIFPixels); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("hidden frames after a zero-size application header = %v", err)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, err := Sanitize(b, GIF)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("Sanitize = %v", err)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Fatalf("rejection allocated %d bytes: frames were decoded", grew)
	}

	// A well-formed application extension (NETSCAPE2.0 loop count) and a
	// zero-size one with no smuggled data are still accepted.
	ok := animation(t, 2, 4, 4)
	if err := gifBudget(ok, MaxGIFFrames, MaxGIFPixels); err != nil {
		t.Fatalf("ordinary animation = %v", err)
	}
	plain := claimed(1, 1, 1)
	plain = append(plain[:len(plain)-1], 0x21, 0xFF, 0x00, 0x00, 0x3B)
	if err := gifBudget(plain, MaxGIFFrames, MaxGIFPixels); err != nil {
		t.Fatalf("empty application extension = %v", err)
	}
}
