package shop

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// pdfDocument writes A4 pages with text, lines and boxes. It uses the
// standard fonts Helvetica and Helvetica-Bold. Positions are millimetres
// from the top left corner.
type pdfDocument struct {
	pages []*bytes.Buffer
	title string
}

const (
	pdfPoint = 72 / 25.4
	pdfWidth = 210.0
	pdfTall  = 297.0
)

func (d *pdfDocument) addPage() { d.pages = append(d.pages, &bytes.Buffer{}) }

func (d *pdfDocument) page() *bytes.Buffer { return d.pages[len(d.pages)-1] }

func (d *pdfDocument) text(x, y, size float64, bold bool, text string) {
	font := "F1"
	if bold {
		font = "F2"
	}
	fmt.Fprintf(d.page(), "BT /%s %.2f Tf %.2f %.2f Td (%s) Tj ET\n", font, size, x*pdfPoint, (pdfTall-y)*pdfPoint, pdfEscape(winAnsi(text)))
}

func (d *pdfDocument) textRight(x, y, size float64, bold bool, text string) {
	d.text(x-textWidth(text, size, bold), y, size, bold, text)
}

func (d *pdfDocument) textCenter(x, y, size float64, bold bool, text string) {
	d.text(x-textWidth(text, size, bold)/2, y, size, bold, text)
}

func (d *pdfDocument) line(x1, y1, x2, y2, width float64, dashed bool) {
	dash := "[] 0 d"
	if dashed {
		dash = "[3 2] 0 d"
	}
	fmt.Fprintf(d.page(), "%s %.2f w %.2f %.2f m %.2f %.2f l S\n", dash, width, x1*pdfPoint, (pdfTall-y1)*pdfPoint, x2*pdfPoint, (pdfTall-y2)*pdfPoint)
}

// box fills a rectangle; gray is 0 for black and 1 for white.
func (d *pdfDocument) box(x, y, width, height, gray float64) {
	fmt.Fprintf(d.page(), "%.2f g %.3f %.3f %.3f %.3f re f 0 g\n", gray, x*pdfPoint, (pdfTall-y-height)*pdfPoint, width*pdfPoint, height*pdfPoint)
}

func (d *pdfDocument) bytes() []byte {
	var out bytes.Buffer
	var offsets []int
	object := func(content string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), content)
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	kids := make([]string, len(d.pages))
	for i := range d.pages {
		kids[i] = fmt.Sprintf("%d 0 R", 6+2*i)
	}
	object("<< /Type /Catalog /Pages 2 0 R >>")
	object(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(kids)))
	object("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	object("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	object(fmt.Sprintf("<< /Title (%s) /Producer (TonkaGo Shop) >>", pdfEscape(winAnsi(d.title))))
	for i, page := range d.pages {
		var packed bytes.Buffer
		writer := zlib.NewWriter(&packed)
		_, _ = writer.Write(page.Bytes())
		_ = writer.Close()
		object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>",
			pdfWidth*pdfPoint, pdfTall*pdfPoint, 7+2*i))
		object(fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", packed.Len(), packed.String()))
	}
	start := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 5 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, start)
	return out.Bytes()
}

func pdfEscape(text []byte) string {
	var out strings.Builder
	for _, value := range text {
		switch {
		case value == '(' || value == ')' || value == '\\':
			out.WriteByte('\\')
			out.WriteByte(value)
		case value < ' ':
			out.WriteByte(' ')
		default:
			out.WriteByte(value)
		}
	}
	return out.String()
}

var winAnsiExtra = map[rune]byte{
	'€': 0x80, '‚': 0x82, '„': 0x84, '…': 0x85, 'Š': 0x8A, 'Œ': 0x8C, 'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94,
	'•': 0x95, '–': 0x96, '—': 0x97, '™': 0x99, 'š': 0x9A, 'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F, '\u202f': 0xA0,
	'ł': 'l', 'Ł': 'L', 'đ': 'd', 'Đ': 'D', 'ı': 'i',
}

// winAnsi converts text for the standard fonts. Letters they do not have
// lose their accent.
func winAnsi(text string) []byte {
	out := make([]byte, 0, len(text))
	for _, r := range norm.NFC.String(text) {
		if r < 0x80 || r >= 0xA0 && r <= 0xFF {
			out = append(out, byte(r))
			continue
		}
		if value, ok := winAnsiExtra[r]; ok {
			out = append(out, value)
			continue
		}
		if base := []rune(norm.NFD.String(string(r)))[0]; base < 0x80 {
			out = append(out, byte(base))
			continue
		}
		out = append(out, '?')
	}
	return out
}

// Widths of the characters 32 to 126 in thousandths of the size.
var (
	helvetica = [95]int{
		278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
		1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
		333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
	}
	helveticaBold = [95]int{
		278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611,
		975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556,
		333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584,
	}
)

// textWidth is the width in millimetres.
func textWidth(text string, size float64, bold bool) float64 {
	widths := &helvetica
	if bold {
		widths = &helveticaBold
	}
	total := 0
	for _, r := range norm.NFD.String(text) {
		switch {
		case r >= ' ' && r <= '~':
			total += widths[r-' ']
		case r >= 0x300 && r <= 0x36F: // an accent takes no room
		case r == 0xA0 || r == 0x202F:
			total += 278
		case r == '–' || r == '’' || r == '•':
			total += 400
		default:
			total += 611
		}
	}
	return float64(total) * size / 1000 / pdfPoint
}

// wrapText breaks a text into lines of at most width millimetres.
func wrapText(text string, size float64, bold bool, width float64) []string {
	lines := []string{}
	for _, paragraph := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		line := ""
		for _, word := range strings.Fields(paragraph) {
			for textWidth(word, size, bold) > width {
				runes := []rune(word)
				cut := len(runes) - 1
				for cut > 1 && textWidth(string(runes[:cut]), size, bold) > width {
					cut--
				}
				if line != "" {
					lines, line = append(lines, line), ""
				}
				lines, word = append(lines, string(runes[:cut])), string(runes[cut:])
			}
			if joined := strings.TrimSpace(line + " " + word); textWidth(joined, size, bold) <= width {
				line = joined
			} else {
				lines, line = append(lines, line), word
			}
		}
		lines = append(lines, line)
	}
	return lines
}
