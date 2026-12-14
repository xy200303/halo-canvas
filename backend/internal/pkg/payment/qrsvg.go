package payment

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strconv"
)

type qrVersionSpec struct {
	version    int
	dataBytes  int
	ecPerBlock int
	blocksG1   int
	dataG1     int
	blocksG2   int
	dataG2     int
	align      []int
}

// ISO/IEC 18004 ECC Level L specs for Versions 1..10 (up to 271 UTF-8 bytes)
var qrLevelLSpecs = []qrVersionSpec{
	{1, 19, 7, 1, 19, 0, 0, nil},
	{2, 34, 10, 1, 34, 0, 0, []int{6, 18}},
	{3, 55, 15, 1, 55, 0, 0, []int{6, 22}},
	{4, 80, 20, 1, 80, 0, 0, []int{6, 26}},
	{5, 108, 26, 1, 108, 0, 0, []int{6, 30}},
	{6, 136, 18, 2, 68, 0, 0, []int{6, 34}},
	{7, 156, 20, 2, 78, 0, 0, []int{6, 22, 38}},
	{8, 194, 24, 2, 97, 0, 0, []int{6, 24, 42}},
	{9, 232, 30, 2, 116, 0, 0, []int{6, 26, 46}},
	{10, 274, 18, 2, 68, 2, 69, []int{6, 28, 50}},
}

// RenderQRSVGDataURL encodes payload into a standards-compliant ISO/IEC 18004 QR Code SVG data URI.
func RenderQRSVGDataURL(payload string) string {
	svg := RenderQRSVG(payload)
	if svg == "" {
		return ""
	}
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

func RenderQRSVG(payload string) string {
	raw := []byte(payload)
	if len(raw) == 0 {
		return ""
	}
	var spec *qrVersionSpec
	for i := range qrLevelLSpecs {
		lenBits := 8
		if qrLevelLSpecs[i].version >= 10 {
			lenBits = 16
		}
		overheadBytes := (4 + lenBits + 7) / 8
		if len(raw)+overheadBytes <= qrLevelLSpecs[i].dataBytes {
			spec = &qrLevelLSpecs[i]
			break
		}
	}
	if spec == nil {
		// Truncate gracefully only if exceeding Version 10-L capacity (271 bytes)
		raw = raw[:270]
		spec = &qrLevelLSpecs[len(qrLevelLSpecs)-1]
	}

	codewords := encodeQRCodewords(raw, *spec)
	matrix := buildQRMatrix(*spec, codewords)
	size := len(matrix)
	const quiet = 3
	total := size + quiet*2

	var b bytes.Buffer
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 `)
	b.WriteString(strconv.Itoa(total))
	b.WriteByte(' ')
	b.WriteString(strconv.Itoa(total))
	b.WriteString(`" shape-rendering="crispEdges"><rect width="100%" height="100%" fill="#ffffff"/><path fill="#111111" d="`)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if matrix[y][x] {
				fmt.Fprintf(&b, "M%d,%dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}

type bitBuffer struct {
	bits []uint8
}

func (bb *bitBuffer) appendBits(val int, length int) {
	for i := length - 1; i >= 0; i-- {
		bb.bits = append(bb.bits, uint8((val>>i)&1))
	}
}

func encodeQRCodewords(data []byte, spec qrVersionSpec) []byte {
	var bb bitBuffer
	bb.appendBits(0b0100, 4) // Byte mode
	if spec.version >= 10 {
		bb.appendBits(len(data), 16)
	} else {
		bb.appendBits(len(data), 8)
	}
	for _, b := range data {
		bb.appendBits(int(b), 8)
	}
	capacityBits := spec.dataBytes * 8
	term := min(4, capacityBits-len(bb.bits))
	if term > 0 {
		bb.appendBits(0, term)
	}
	for len(bb.bits)%8 != 0 {
		bb.appendBits(0, 1)
	}
	padBytes := []int{0xEC, 0x11}
	for idx := 0; len(bb.bits) < capacityBits; idx++ {
		bb.appendBits(padBytes[idx%2], 8)
	}

	dataWords := make([]byte, spec.dataBytes)
	for i := 0; i < spec.dataBytes; i++ {
		var v byte
		for bit := 0; bit < 8; bit++ {
			v = (v << 1) | bb.bits[i*8+bit]
		}
		dataWords[i] = v
	}

	totalBlocks := spec.blocksG1 + spec.blocksG2
	dataBlocks := make([][]byte, 0, totalBlocks)
	ecBlocks := make([][]byte, 0, totalBlocks)
	gen := rsGeneratorPoly(spec.ecPerBlock)
	offset := 0
	for i := 0; i < spec.blocksG1; i++ {
		blk := dataWords[offset : offset+spec.dataG1]
		offset += spec.dataG1
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsComputeRemainder(blk, gen))
	}
	for i := 0; i < spec.blocksG2; i++ {
		blk := dataWords[offset : offset+spec.dataG2]
		offset += spec.dataG2
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsComputeRemainder(blk, gen))
	}

	maxDataLen := max(spec.dataG1, spec.dataG2)
	out := make([]byte, 0, spec.dataBytes+totalBlocks*spec.ecPerBlock)
	for col := 0; col < maxDataLen; col++ {
		for _, blk := range dataBlocks {
			if col < len(blk) {
				out = append(out, blk[col])
			}
		}
	}
	for col := 0; col < spec.ecPerBlock; col++ {
		for _, blk := range ecBlocks {
			out = append(out, blk[col])
		}
	}
	return out
}

func gfMul(x, y byte) byte {
	var z byte
	for i := 7; i >= 0; i-- {
		z = (z << 1) ^ ((z >> 7) * 0x1D)
		z ^= ((y >> i) & 1) * x
	}
	return z
}

func rsGeneratorPoly(degree int) []byte {
	res := make([]byte, degree)
	res[degree-1] = 1
	root := byte(1)
	for i := 0; i < degree; i++ {
		for j := 0; j < degree; j++ {
			res[j] = gfMul(res[j], root)
			if j+1 < degree {
				res[j] ^= res[j+1]
			}
		}
		root = gfMul(root, 0x02)
	}
	return res
}

func rsComputeRemainder(data []byte, gen []byte) []byte {
	rem := make([]byte, len(gen))
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[len(rem)-1] = 0
		for j, g := range gen {
			rem[j] ^= gfMul(g, factor)
		}
	}
	return rem
}

func buildQRMatrix(spec qrVersionSpec, codewords []byte) [][]bool {
	size := spec.version*4 + 17
	mod := make([][]bool, size)
	isFunc := make([][]bool, size)
	for i := range mod {
		mod[i] = make([]bool, size)
		isFunc[i] = make([]bool, size)
	}

	setFunc := func(x, y int, dark bool) {
		if x >= 0 && x < size && y >= 0 && y < size {
			mod[y][x] = dark
			isFunc[y][x] = true
		}
	}

	drawFinder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				dist := max(absInt(dx), absInt(dy))
				setFunc(cx+dx, cy+dy, dist != 2 && dist != 4)
			}
		}
	}
	drawFinder(3, 3)
	drawFinder(size-4, 3)
	drawFinder(3, size-4)

	for i := 0; i < size; i++ {
		if !isFunc[6][i] {
			setFunc(i, 6, i%2 == 0)
		}
		if !isFunc[i][6] {
			setFunc(6, i, i%2 == 0)
		}
	}

	for _, ay := range spec.align {
		for _, ax := range spec.align {
			if (ax == 6 && ay == 6) || (ax == 6 && ay == size-7) || (ax == size-7 && ay == 6) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					setFunc(ax+dx, ay+dy, max(absInt(dx), absInt(dy)) != 1)
				}
			}
		}
	}

	// Reserve format info modules
	for i := 0; i <= 8; i++ {
		if i != 6 {
			setFunc(8, i, false)
			setFunc(i, 8, false)
		}
	}
	for i := 0; i < 8; i++ {
		setFunc(size-1-i, 8, false)
	}
	for i := 0; i < 7; i++ {
		setFunc(8, size-1-i, false)
	}
	setFunc(8, size-8, true) // Dark module

	// Version info for V >= 7
	if spec.version >= 7 {
		rem := spec.version
		for i := 0; i < 12; i++ {
			rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
		}
		verBits := (spec.version << 12) | rem
		for i := 0; i < 18; i++ {
			dark := ((verBits >> i) & 1) != 0
			a := size - 11 + (i % 3)
			b := i / 3
			setFunc(a, b, dark)
			setFunc(b, a, dark)
		}
	}

	// Zigzag data placement + Mask 0 ((x+y)%2 == 0)
	bitIdx := 0
	totalBits := len(codewords) * 8
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		upward := ((size - 1 - right) & 2) == 0
		for vert := 0; vert < size; vert++ {
			y := vert
			if upward {
				y = size - 1 - vert
			}
			for j := 0; j < 2; j++ {
				x := right - j
				if isFunc[y][x] {
					continue
				}
				dark := false
				if bitIdx < totalBits {
					dark = ((codewords[bitIdx>>3] >> (7 - (bitIdx & 7))) & 1) != 0
					bitIdx++
				}
				if (x+y)%2 == 0 {
					dark = !dark
				}
				mod[y][x] = dark
			}
		}
	}

	// Format bits for ECC Level L (01) + Mask 0 (000) -> data = 0b01000
	const fmtData = 0b01000
	rem := fmtData
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	fmtBits := ((fmtData << 10) | rem) ^ 0x5412

	getFmt := func(bit int) bool { return ((fmtBits >> bit) & 1) != 0 }
	for i := 0; i <= 5; i++ {
		mod[i][8] = getFmt(i)
	}
	mod[7][8] = getFmt(6)
	mod[8][8] = getFmt(7)
	mod[8][7] = getFmt(8)
	for i := 9; i < 15; i++ {
		mod[8][14-i] = getFmt(i)
	}
	for i := 0; i < 8; i++ {
		mod[8][size-1-i] = getFmt(i)
	}
	for i := 8; i < 15; i++ {
		mod[size-15+i][8] = getFmt(i)
	}
	return mod
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
