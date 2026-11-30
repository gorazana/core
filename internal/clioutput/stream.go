package clioutput

import (
	"bytes"
	"github.com/charmbracelet/x/ansi"
	"io"
)

// Stream removes terminal controls when plain output was requested. The parser
// belongs to this stream, so escape sequences and UTF-8 may span writes.
func Stream(dst io.Writer) io.Writer {
	if current == nil || !current.NoColor || dst == io.Discard {
		return dst
	}
	if _, ok := dst.(*plainStream); ok {
		return dst
	}
	w := &plainStream{dst: dst}
	w.parser.SetParamsSize(32)
	w.parser.SetDataSize(1) // String controls are discarded, regardless of length.
	w.parser.SetHandler(ansi.Handler{
		Print: func(r rune) { w.text.WriteRune(r) },
		Execute: func(b byte) {
			if b == '\n' || b == '\t' || b == '\r' {
				w.text.WriteByte(b)
			}
		},
	})
	return w
}

type plainStream struct {
	dst    io.Writer
	parser ansi.Parser
	text   bytes.Buffer
}

func (w *plainStream) Write(p []byte) (int, error) {
	w.text.Reset()
	for _, b := range p {
		w.parser.Advance(b)
	}
	if _, err := w.text.WriteTo(w.dst); err != nil {
		return 0, err
	}
	return len(p), nil
}
