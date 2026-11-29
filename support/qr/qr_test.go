package qr

import (
	"bytes"
	"strings"
	"testing"
)

func TestQRStructure(t *testing.T) {
	for _, tc := range []struct {
		content string
		size    int
	}{{"A", 21}, {"https://tenant.example.test/verify/ABCD-EFGH-JKLM", 33}, {strings.Repeat("x", 200), 57}} {
		matrix, err := Encode([]byte(tc.content))
		if err != nil {
			t.Fatal(err)
		}
		if len(matrix) != tc.size {
			t.Fatalf("%q: size %d want %d", tc.content, len(matrix), tc.size)
		}
		// Finder pattern corners are dark and the separators light.
		n := len(matrix)
		for _, p := range [][2]int{{0, 0}, {n - 1, 0}, {0, n - 1}} {
			if !matrix[p[1]][p[0]] {
				t.Fatalf("finder corner %v not dark", p)
			}
		}
		if matrix[7][7] || !matrix[n-8][8] {
			t.Fatal("separator or dark module misplaced")
		}
		// The two format-information copies must agree.
		var first, second int
		for i := 0; i <= 5; i++ {
			first |= b2i(matrix[i][8]) << i
		}
		first |= b2i(matrix[7][8])<<6 | b2i(matrix[8][8])<<7 | b2i(matrix[8][7])<<8
		for i := 9; i < 15; i++ {
			first |= b2i(matrix[8][14-i]) << i
		}
		for i := 0; i < 8; i++ {
			second |= b2i(matrix[8][n-1-i]) << i
		}
		for i := 8; i < 15; i++ {
			second |= b2i(matrix[n-15+i][8]) << i
		}
		if first != second {
			t.Fatalf("format copies differ: %015b %015b", first, second)
		}
		if level := (first ^ 0x5412) >> 13; level != 0 {
			t.Fatalf("error correction level bits = %b, want M (00)", level)
		}
	}
	if _, err := Encode(bytes.Repeat([]byte("x"), 400)); err == nil {
		t.Fatal("oversized content must be refused")
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
