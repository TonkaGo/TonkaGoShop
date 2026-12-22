package shop

import "errors"

// A small QR code encoder for the Swiss QR bill: byte mode, error
// correction level M, versions 1 to 25 (ISO/IEC 18004).

var errQRTooLong = errors.New("shop: the text is too long for a QR code")

// Error correction codewords per block and number of blocks for level M.
var (
	qrECC    = [26]int{0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26, 26, 28, 28, 28, 28}
	qrBlocks = [26]int{0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16, 17, 17, 18, 20, 21}
)

type qrCode struct {
	size     int
	dark     [][]bool
	reserved [][]bool
}

func qrRawCodewords(version int) int {
	bits := (16*version+128)*version + 64
	if version >= 2 {
		align := version/7 + 2
		bits -= (25*align-10)*align - 55
		if version >= 7 {
			bits -= 36
		}
	}
	return bits / 8
}

// encodeQR returns the modules of the smallest code for the text.
func encodeQR(text string) ([][]bool, error) {
	data := []byte(text)
	for version := 1; version < len(qrECC); version++ {
		capacity := qrRawCodewords(version) - qrECC[version]*qrBlocks[version]
		lengthBits := 8
		if version >= 10 {
			lengthBits = 16
		}
		if 4+lengthBits+8*len(data) > capacity*8 {
			continue
		}
		bits := qrBits{}
		bits.add(4, 4)
		bits.add(len(data), lengthBits)
		for _, value := range data {
			bits.add(int(value), 8)
		}
		bits.add(0, min(4, capacity*8-len(bits)))
		bits.add(0, (8-len(bits)%8)%8)
		for pad := 0xEC; len(bits) < capacity*8; pad ^= 0xEC ^ 0x11 {
			bits.add(pad, 8)
		}
		return qrDraw(version, qrInterleave(version, bits.bytes())), nil
	}
	return nil, errQRTooLong
}

type qrBits []bool

func (b *qrBits) add(value, count int) {
	for i := count - 1; i >= 0; i-- {
		*b = append(*b, value>>i&1 == 1)
	}
}

func (b qrBits) bytes() []byte {
	out := make([]byte, len(b)/8)
	for i, bit := range b {
		if bit {
			out[i/8] |= 1 << (7 - i%8)
		}
	}
	return out
}

// qrInterleave adds the error correction to the blocks and mixes them.
func qrInterleave(version int, data []byte) []byte {
	count, ecc := qrBlocks[version], qrECC[version]
	raw := qrRawCodewords(version)
	short := count - raw%count
	size := raw/count - ecc // data codewords of a short block
	divisor := qrDivisor(ecc)
	blocks, codes := make([][]byte, count), make([][]byte, count)
	for i := range blocks {
		length := size
		if i >= short {
			length++
		}
		blocks[i], data = data[:length], data[length:]
		codes[i] = qrRemainder(blocks[i], divisor)
	}
	out := make([]byte, 0, raw)
	for column := range size + 1 {
		for _, block := range blocks {
			if column < len(block) {
				out = append(out, block[column])
			}
		}
	}
	for column := range ecc {
		for _, code := range codes {
			out = append(out, code[column])
		}
	}
	return out
}

func qrMultiply(x, y byte) byte {
	product := 0
	for i := 7; i >= 0; i-- {
		product = product<<1 ^ product>>7*0x11D
		product ^= int(y>>i&1) * int(x)
	}
	return byte(product)
}

func qrDivisor(degree int) []byte {
	result := make([]byte, degree)
	result[degree-1] = 1
	root := byte(1)
	for range degree {
		for i := range result {
			result[i] = qrMultiply(result[i], root)
			if i+1 < degree {
				result[i] ^= result[i+1]
			}
		}
		root = qrMultiply(root, 2)
	}
	return result
}

func qrRemainder(data, divisor []byte) []byte {
	result := make([]byte, len(divisor))
	for _, value := range data {
		factor := value ^ result[0]
		copy(result, result[1:])
		result[len(result)-1] = 0
		for i := range result {
			result[i] ^= qrMultiply(divisor[i], factor)
		}
	}
	return result
}

func qrDraw(version int, codewords []byte) [][]bool {
	size := version*4 + 17
	code := &qrCode{size: size, dark: make([][]bool, size), reserved: make([][]bool, size)}
	for i := range size {
		code.dark[i], code.reserved[i] = make([]bool, size), make([]bool, size)
	}
	code.patterns(version)
	code.codewords(codewords)
	best, lowest := 0, -1
	for mask := range 8 {
		code.mask(mask)
		code.format(mask)
		if penalty := code.penalty(); lowest < 0 || penalty < lowest {
			best, lowest = mask, penalty
		}
		code.mask(mask) // the same step again takes it back
	}
	code.mask(best)
	code.format(best)
	return code.dark
}

// set fills a module of a fixed pattern; x is the column.
func (c *qrCode) set(x, y int, dark bool) {
	c.dark[y][x], c.reserved[y][x] = dark, true
}

func (c *qrCode) patterns(version int) {
	for i := range c.size {
		c.set(6, i, i%2 == 0)
		c.set(i, 6, i%2 == 0)
	}
	for _, corner := range [][2]int{{3, 3}, {c.size - 4, 3}, {3, c.size - 4}} {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := corner[0]+dx, corner[1]+dy
				if x >= 0 && x < c.size && y >= 0 && y < c.size {
					distance := max(qrAbs(dx), qrAbs(dy))
					c.set(x, y, distance != 2 && distance != 4)
				}
			}
		}
	}
	positions := qrAlignment(version, c.size)
	last := len(positions) - 1
	for i, x := range positions {
		for j, y := range positions {
			if i == 0 && j == 0 || i == 0 && j == last || i == last && j == 0 {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					c.set(x+dx, y+dy, max(qrAbs(dx), qrAbs(dy)) != 1)
				}
			}
		}
	}
	c.format(0)
	if version >= 7 {
		rest := version
		for range 12 {
			rest = rest<<1 ^ rest>>11*0x1F25
		}
		bits := version<<12 | rest
		for i := range 18 {
			a, b := c.size-11+i%3, i/3
			c.set(a, b, bits>>i&1 == 1)
			c.set(b, a, bits>>i&1 == 1)
		}
	}
}

func qrAlignment(version, size int) []int {
	if version == 1 {
		return nil
	}
	count := version/7 + 2
	step := (version*8 + count*3 + 5) / (count*4 - 4) * 2
	positions := make([]int, count)
	positions[0] = 6
	for i := 1; i < count; i++ {
		positions[i] = size - 7 - (count-1-i)*step
	}
	return positions
}

// format draws the level (M) and the mask, twice.
func (c *qrCode) format(mask int) {
	rest := mask // level M is 00
	for range 10 {
		rest = rest<<1 ^ rest>>9*0x537
	}
	bits := (mask<<10 | rest) ^ 0x5412
	bit := func(i int) bool { return bits>>i&1 == 1 }
	for i := range 6 {
		c.set(8, i, bit(i))
	}
	c.set(8, 7, bit(6))
	c.set(8, 8, bit(7))
	c.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		c.set(14-i, 8, bit(i))
	}
	for i := range 8 {
		c.set(c.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		c.set(8, c.size-15+i, bit(i))
	}
	c.set(8, c.size-8, true)
}

func (c *qrCode) codewords(data []byte) {
	i := 0
	for right := c.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := range c.size {
			for column := range 2 {
				x, y := right-column, step
				if (right+1)&2 == 0 {
					y = c.size - 1 - step
				}
				if !c.reserved[y][x] && i < len(data)*8 {
					c.dark[y][x] = data[i/8]>>(7-i%8)&1 == 1
					i++
				}
			}
		}
	}
}

func (c *qrCode) mask(mask int) {
	for y := range c.size {
		for x := range c.size {
			if c.reserved[y][x] {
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
			c.dark[y][x] = c.dark[y][x] != invert
		}
	}
}

// penalty rates how hard the code is to scan.
func (c *qrCode) penalty() int {
	total, dark := 0, 0
	finder := [2][11]bool{
		{true, false, true, true, true, false, true, false, false, false, false},
		{false, false, false, false, true, false, true, true, true, false, true},
	}
	for _, at := range []func(i, j int) bool{
		func(i, j int) bool { return c.dark[i][j] },
		func(i, j int) bool { return c.dark[j][i] },
	} {
		for i := range c.size {
			run := 0
			for j := range c.size {
				if j > 0 && at(i, j) == at(i, j-1) {
					run++
				} else {
					run = 1
				}
				if run == 5 {
					total += 3
				} else if run > 5 {
					total++
				}
				for _, pattern := range finder {
					if j+11 > c.size {
						continue
					}
					found := true
					for k, want := range pattern {
						if at(i, j+k) != want {
							found = false
							break
						}
					}
					if found {
						total += 40
					}
				}
			}
		}
	}
	for y := range c.size {
		for x := range c.size {
			if c.dark[y][x] {
				dark++
			}
			if x+1 < c.size && y+1 < c.size && c.dark[y][x] == c.dark[y][x+1] && c.dark[y][x] == c.dark[y+1][x] && c.dark[y][x] == c.dark[y+1][x+1] {
				total += 3
			}
		}
	}
	return total + qrAbs(dark*20-c.size*c.size*10)/(c.size*c.size)*10
}

func qrAbs(value int) int { return max(value, -value) }
