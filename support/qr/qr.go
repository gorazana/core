// Package qr encodes QR codes (byte mode, error-correction level M, versions
// 1 to 10) as a module matrix. It has no dependencies; Documentation draws
// codes on documents and Access shows authenticator enrolment codes.
package qr

import "errors"

// ErrCodeTooLong rejects content that does not fit the supported versions.
var ErrTooLong = errors.New("content is too long for a QR code")

// qrVersion describes error-correction level M block structure.
type qrVersion struct {
	ecPerBlock int
	groups     [][2]int // {blocks, data codewords per block}
	alignment  []int
}

var qrVersions = []qrVersion{
	{},
	{10, [][2]int{{1, 16}}, nil},
	{16, [][2]int{{1, 28}}, []int{6, 18}},
	{26, [][2]int{{1, 44}}, []int{6, 22}},
	{18, [][2]int{{2, 32}}, []int{6, 26}},
	{24, [][2]int{{2, 43}}, []int{6, 30}},
	{16, [][2]int{{4, 27}}, []int{6, 34}},
	{18, [][2]int{{4, 31}}, []int{6, 22, 38}},
	{22, [][2]int{{2, 38}, {2, 39}}, []int{6, 24, 42}},
	{22, [][2]int{{3, 36}, {2, 37}}, []int{6, 26, 46}},
	{26, [][2]int{{4, 43}, {1, 44}}, []int{6, 28, 50}},
}

func (v qrVersion) dataCodewords() int {
	total := 0
	for _, g := range v.groups {
		total += g[0] * g[1]
	}
	return total
}

// Encode encodes content in byte mode at error-correction level M and
// returns the module matrix (true is dark), without the quiet zone.
func Encode(content []byte) ([][]bool, error) {
	version := 0
	for v := 1; v < len(qrVersions); v++ {
		countBits := 8
		if v >= 10 {
			countBits = 16
		}
		if 4+countBits+8*len(content) <= 8*qrVersions[v].dataCodewords() {
			version = v
			break
		}
	}
	if version == 0 {
		return nil, ErrTooLong
	}
	spec := qrVersions[version]
	data := qrData(content, version, spec.dataCodewords())
	codewords := qrInterleave(data, spec)
	size := 17 + 4*version
	q := &qrMatrix{size: size, dark: make([][]bool, size), fixed: make([][]bool, size)}
	for i := range q.dark {
		q.dark[i] = make([]bool, size)
		q.fixed[i] = make([]bool, size)
	}
	q.functionPatterns(version, spec.alignment)
	q.placeData(codewords)
	best, bestPenalty := 0, -1
	for mask := 0; mask < 8; mask++ {
		q.applyMask(mask)
		q.formatBits(mask)
		if penalty := q.penalty(); bestPenalty < 0 || penalty < bestPenalty {
			best, bestPenalty = mask, penalty
		}
		q.applyMask(mask)
	}
	q.applyMask(best)
	q.formatBits(best)
	return q.dark, nil
}

func qrData(content []byte, version, capacity int) []byte {
	var bits []bool
	put := func(value, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, (value>>i)&1 == 1)
		}
	}
	put(0b0100, 4)
	if version >= 10 {
		put(len(content), 16)
	} else {
		put(len(content), 8)
	}
	for _, b := range content {
		put(int(b), 8)
	}
	for i := 0; i < 4 && len(bits) < capacity*8; i++ {
		bits = append(bits, false)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	out := make([]byte, 0, capacity)
	for i := 0; i < len(bits); i += 8 {
		var b byte
		for j := 0; j < 8; j++ {
			if bits[i+j] {
				b |= 1 << (7 - j)
			}
		}
		out = append(out, b)
	}
	for pad := byte(0xEC); len(out) < capacity; pad ^= 0xEC ^ 0x11 {
		out = append(out, pad)
	}
	return out
}

func qrInterleave(data []byte, spec qrVersion) []byte {
	var blocks, ecs [][]byte
	at := 0
	generator := rsGenerator(spec.ecPerBlock)
	for _, g := range spec.groups {
		for b := 0; b < g[0]; b++ {
			block := data[at : at+g[1]]
			at += g[1]
			blocks = append(blocks, block)
			ecs = append(ecs, rsRemainder(block, generator))
		}
	}
	var out []byte
	for i := 0; ; i++ {
		added := false
		for _, block := range blocks {
			if i < len(block) {
				out = append(out, block[i])
				added = true
			}
		}
		if !added {
			break
		}
	}
	for i := 0; i < spec.ecPerBlock; i++ {
		for _, ec := range ecs {
			out = append(out, ec[i])
		}
	}
	return out
}

func gfMul(a, b byte) byte {
	var product byte
	for b > 0 {
		if b&1 == 1 {
			product ^= a
		}
		carry := a & 0x80
		a <<= 1
		if carry != 0 {
			a ^= 0x1D
		}
		b >>= 1
	}
	return product
}

// rsGenerator returns the coefficients of the degree-n generator polynomial,
// highest degree first, excluding the leading 1.
func rsGenerator(n int) []byte {
	result := make([]byte, n)
	result[n-1] = 1
	root := byte(1)
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			result[j] = gfMul(result[j], root)
			if j+1 < n {
				result[j] ^= result[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	return result
}

func rsRemainder(data, generator []byte) []byte {
	result := make([]byte, len(generator))
	for _, b := range data {
		factor := b ^ result[0]
		copy(result, result[1:])
		result[len(result)-1] = 0
		for i := range result {
			result[i] ^= gfMul(generator[i], factor)
		}
	}
	return result
}

type qrMatrix struct {
	size  int
	dark  [][]bool
	fixed [][]bool
}

func (q *qrMatrix) set(x, y int, dark bool) {
	q.dark[y][x] = dark
	q.fixed[y][x] = true
}

func (q *qrMatrix) functionPatterns(version int, alignment []int) {
	for i := 0; i < q.size; i++ {
		q.set(6, i, i%2 == 0)
		q.set(i, 6, i%2 == 0)
	}
	for _, corner := range [][2]int{{3, 3}, {q.size - 4, 3}, {3, q.size - 4}} {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := corner[0]+dx, corner[1]+dy
				if x < 0 || y < 0 || x >= q.size || y >= q.size {
					continue
				}
				d := max(abs(dx), abs(dy))
				q.set(x, y, d != 2 && d != 4)
			}
		}
	}
	last := len(alignment) - 1
	for i, cy := range alignment {
		for j, cx := range alignment {
			if (i == 0 && j == 0) || (i == 0 && j == last) || (i == last && j == 0) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					q.set(cx+dx, cy+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	// Reserve format areas; formatBits writes them.
	q.formatBits(0)
	if version >= 7 {
		rem := version
		for i := 0; i < 12; i++ {
			rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
		}
		bits := version<<12 | rem
		for i := 0; i < 18; i++ {
			bit := (bits>>i)&1 == 1
			a, b := q.size-11+i%3, i/3
			q.set(a, b, bit)
			q.set(b, a, bit)
		}
	}
}

func (q *qrMatrix) formatBits(mask int) {
	data := 0<<3 | mask // level M is 00
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := (data<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return (bits>>i)&1 == 1 }
	for i := 0; i <= 5; i++ {
		q.set(8, i, bit(i))
	}
	q.set(8, 7, bit(6))
	q.set(8, 8, bit(7))
	q.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		q.set(14-i, 8, bit(i))
	}
	for i := 0; i < 8; i++ {
		q.set(q.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		q.set(8, q.size-15+i, bit(i))
	}
	q.set(8, q.size-8, true)
}

func (q *qrMatrix) placeData(codewords []byte) {
	i := 0
	total := len(codewords) * 8
	for right := q.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < q.size; vert++ {
			for j := 0; j < 2; j++ {
				x := right - j
				upward := (right+1)&2 == 0
				y := vert
				if upward {
					y = q.size - 1 - vert
				}
				if q.fixed[y][x] {
					continue
				}
				if i < total {
					q.dark[y][x] = (codewords[i>>3]>>(7-uint(i&7)))&1 == 1
					i++
				}
			}
		}
	}
}

func (q *qrMatrix) applyMask(mask int) {
	for y := 0; y < q.size; y++ {
		for x := 0; x < q.size; x++ {
			if q.fixed[y][x] {
				continue
			}
			var invert bool
			switch mask {
			case 0:
				invert = (x+y)%2 == 0
			case 1:
				invert = y%2 == 0
			case 2:
				invert = x%3 == 0
			case 3:
				invert = (x+y)%3 == 0
			case 4:
				invert = (x/3+y/2)%2 == 0
			case 5:
				invert = x*y%2+x*y%3 == 0
			case 6:
				invert = (x*y%2+x*y%3)%2 == 0
			case 7:
				invert = ((x+y)%2+x*y%3)%2 == 0
			}
			if invert {
				q.dark[y][x] = !q.dark[y][x]
			}
		}
	}
}

func (q *qrMatrix) penalty() int {
	n := q.size
	penalty := 0
	at := func(x, y int, vertical bool) bool {
		if vertical {
			return q.dark[x][y]
		}
		return q.dark[y][x]
	}
	for _, vertical := range []bool{false, true} {
		for y := 0; y < n; y++ {
			run := 1
			for x := 1; x <= n; x++ {
				if x < n && at(x, y, vertical) == at(x-1, y, vertical) {
					run++
					continue
				}
				if run >= 5 {
					penalty += 3 + run - 5
				}
				run = 1
			}
			for x := 0; x+10 < n; x++ {
				a := []bool{true, false, true, true, true, false, true, false, false, false, false}
				matchA, matchB := true, true
				for k := 0; k < 11; k++ {
					v := at(x+k, y, vertical)
					if v != a[k] {
						matchA = false
					}
					if v != a[10-k] {
						matchB = false
					}
				}
				if matchA {
					penalty += 40
				}
				if matchB {
					penalty += 40
				}
			}
		}
	}
	dark := 0
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if q.dark[y][x] {
				dark++
			}
			if x+1 < n && y+1 < n {
				c := q.dark[y][x]
				if q.dark[y][x+1] == c && q.dark[y+1][x] == c && q.dark[y+1][x+1] == c {
					penalty += 3
				}
			}
		}
	}
	percent := dark * 100 / (n * n)
	penalty += abs(percent-50) / 5 * 10
	return penalty
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
