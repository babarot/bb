package preview

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	"golang.org/x/image/draw"
)

// MaxBytes is the most memory a decoded image may take: a small file can
// say it is huge, and decoding it would take all the memory.
const MaxBytes = 128 << 20

// ErrTooLarge is the error of an image larger than MaxBytes decoded.
var ErrTooLarge = errors.New("too large to show")

// Decode decodes the image data holds, unless it would take more than
// MaxBytes.
func Decode(data []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	// 4 bytes a pixel, 8 for 16 bits a channel.
	bpp := 4
	switch cfg.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
		bpp = 8
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxBytes/bpp/cfg.Height {
		return nil, fmt.Errorf("%d×%d pixels: %w", cfg.Width, cfg.Height, ErrTooLarge)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// Cells are how many columns and rows an image of pw by ph pixels takes
// to fit in w columns by h rows of cell pixels each, keeping its aspect
// ratio. An image smaller than that is not stretched.
func Cells(pw, ph, w, h int, cell image.Point) (cols, rows int) {
	h = min(h, len(placeholderDiacritics))
	iw := float64(pw) / float64(cell.X)
	ih := float64(ph) / float64(cell.Y)
	scale := min(1, float64(w)/iw, float64(h)/ih)
	cols = min(w, max(1, int(math.Round(iw*scale))))
	rows = min(h, max(1, int(math.Round(ih*scale))))
	return cols, rows
}

// halfCell is the pixels of a cell drawn with half blocks: the upper one
// in the foreground of ▀, the lower one in its background.
var halfCell = image.Pt(1, 2)

// HalfBlocks draws img in at most w columns by h rows of half blocks, for
// a terminal that does not draw images. It keeps its aspect ratio, and a
// pixel less than half opaque is left to the background.
func HalfBlocks(img image.Image, w, h int) []string {
	b := img.Bounds()
	cols, rows := Cells(b.Dx(), b.Dy(), max(1, w), max(1, h), halfCell)
	dst := image.NewNRGBA(image.Rect(0, 0, cols*halfCell.X, rows*halfCell.Y))
	// CatmullRom keeps thin lines that ApproxBiLinear drops, but takes
	// memory in step with the source's size along each axis: it scales
	// only the last 4 times, from an image no larger than that on either
	// axis.
	if mid := dst.Bounds().Size().Mul(4); b.Dx() > mid.X || b.Dy() > mid.Y {
		mid = image.Pt(min(b.Dx(), mid.X), min(b.Dy(), mid.Y))
		m := image.NewNRGBA(image.Rectangle{Max: mid})
		draw.ApproxBiLinear.Scale(m, m.Bounds(), img, b, draw.Src, nil)
		img, b = m, m.Bounds()
	}
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	out := make([]string, rows)
	for r := range out {
		var s strings.Builder
		for x := range cols {
			s.WriteString(halfBlock(dst.NRGBAAt(x, 2*r), dst.NRGBAAt(x, 2*r+1)))
		}
		s.WriteString("\x1b[39;49m")
		out[r] = s.String()
	}
	return out
}

func halfBlock(top, bottom color.NRGBA) string {
	switch t, b := top.A >= 0x80, bottom.A >= 0x80; {
	case t && b:
		return rgb(38, top) + rgb(48, bottom) + "▀"
	case t:
		return "\x1b[49m" + rgb(38, top) + "▀"
	case b:
		return "\x1b[49m" + rgb(38, bottom) + "▄"
	}
	return "\x1b[39;49m "
}

func rgb(sgr int, c color.NRGBA) string {
	return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm", sgr, c.R, c.G, c.B)
}

// Kitty is the sequence that sends img to a terminal that draws images
// with the kitty graphics protocol, as image id, to be drawn on cols by
// rows cells of cell pixels each. A cell of unknown size (known false)
// may be on a dense display, so twice the pixels are sent.
func Kitty(img image.Image, id, cols, rows int, cell image.Point, known bool) (string, error) {
	px := image.Pt(cols*cell.X, rows*cell.Y)
	if !known {
		px = px.Mul(2)
	}
	var seq strings.Builder
	err := kitty.EncodeGraphics(&seq, shrink(img, px.X, px.Y), &kitty.Options{
		Action: kitty.TransmitAndPut,
		ID:     id,
		Quiet:  2,
		// EncodeGraphics sends nothing unless told how.
		Transmission:     kitty.Direct,
		Format:           kitty.PNG,
		Chunk:            true,
		VirtualPlacement: true,
		DoNotMoveCursor:  true,
		Columns:          cols,
		Rows:             rows,
	})
	return seq.String(), err
}

// shrink scales img down to fit in w by h pixels; a smaller image is
// returned as it is.
func shrink(img image.Image, w, h int) image.Image {
	b := img.Bounds()
	if b.Dx() <= w && b.Dy() <= h {
		return img
	}
	if b.Dx()*h > b.Dy()*w {
		h = max(1, b.Dy()*w/b.Dx())
	} else {
		w = max(1, b.Dx()*h/b.Dy())
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

// Placeholders are rows lines of cols cells on which a terminal draws the
// image id: the color carries the ID, and the marks on the first cell of
// a line its row.
func Placeholders(id, cols, rows int) []string {
	fgc := fmt.Sprintf("\x1b[38;2;%d;%d;%dm", id>>16&0xff, id>>8&0xff, id&0xff)
	rest := strings.Repeat(string(kitty.Placeholder), cols-1)
	out := make([]string, rows)
	for r := range out {
		out[r] = fgc + string(kitty.Placeholder) + string(placeholderDiacritics[r]) + string(placeholderDiacritics[0]) + rest + "\x1b[39m"
	}
	return out
}

// DeleteImages is the sequence that frees the images ids in the terminal.
func DeleteImages(ids []int) string {
	var s strings.Builder
	for _, id := range ids {
		s.WriteString(ansi.KittyGraphics(nil, "a=d", "d=I", fmt.Sprintf("i=%d", id), "q=2"))
	}
	return s.String()
}

// placeholderDiacritics are the combining marks that number the rows and
// columns of the placeholders, from kitty's gen/rowcolumn-diacritics.txt
var placeholderDiacritics = []rune{
	0x0305, 0x030D, 0x030E, 0x0310, 0x0312, 0x033D, 0x033E, 0x033F, 0x0346, 0x034A,
	0x034B, 0x034C, 0x0350, 0x0351, 0x0352, 0x0357, 0x035B, 0x0363, 0x0364, 0x0365,
	0x0366, 0x0367, 0x0368, 0x0369, 0x036A, 0x036B, 0x036C, 0x036D, 0x036E, 0x036F,
	0x0483, 0x0484, 0x0485, 0x0486, 0x0487, 0x0592, 0x0593, 0x0594, 0x0595, 0x0597,
	0x0598, 0x0599, 0x059C, 0x059D, 0x059E, 0x059F, 0x05A0, 0x05A1, 0x05A8, 0x05A9,
	0x05AB, 0x05AC, 0x05AF, 0x05C4, 0x0610, 0x0611, 0x0612, 0x0613, 0x0614, 0x0615,
	0x0616, 0x0617, 0x0657, 0x0658, 0x0659, 0x065A, 0x065B, 0x065D, 0x065E, 0x06D6,
	0x06D7, 0x06D8, 0x06D9, 0x06DA, 0x06DB, 0x06DC, 0x06DF, 0x06E0, 0x06E1, 0x06E2,
	0x06E4, 0x06E7, 0x06E8, 0x06EB, 0x06EC, 0x0730, 0x0732, 0x0733, 0x0735, 0x0736,
	0x073A, 0x073D, 0x073F, 0x0740, 0x0741, 0x0743, 0x0745, 0x0747, 0x0749, 0x074A,
	0x07EB, 0x07EC, 0x07ED, 0x07EE, 0x07EF, 0x07F0, 0x07F1, 0x07F3, 0x0816, 0x0817,
	0x0818, 0x0819, 0x081B, 0x081C, 0x081D, 0x081E, 0x081F, 0x0820, 0x0821, 0x0822,
	0x0823, 0x0825, 0x0826, 0x0827, 0x0829, 0x082A, 0x082B, 0x082C, 0x082D, 0x0951,
	0x0953, 0x0954, 0x0F82, 0x0F83, 0x0F86, 0x0F87, 0x135D, 0x135E, 0x135F, 0x17DD,
	0x193A, 0x1A17, 0x1A75, 0x1A76, 0x1A77, 0x1A78, 0x1A79, 0x1A7A, 0x1A7B, 0x1A7C,
	0x1B6B, 0x1B6D, 0x1B6E, 0x1B6F, 0x1B70, 0x1B71, 0x1B72, 0x1B73, 0x1CD0, 0x1CD1,
	0x1CD2, 0x1CDA, 0x1CDB, 0x1CE0, 0x1DC0, 0x1DC1, 0x1DC3, 0x1DC4, 0x1DC5, 0x1DC6,
	0x1DC7, 0x1DC8, 0x1DC9, 0x1DCB, 0x1DCC, 0x1DD1, 0x1DD2, 0x1DD3, 0x1DD4, 0x1DD5,
	0x1DD6, 0x1DD7, 0x1DD8, 0x1DD9, 0x1DDA, 0x1DDB, 0x1DDC, 0x1DDD, 0x1DDE, 0x1DDF,
	0x1DE0, 0x1DE1, 0x1DE2, 0x1DE3, 0x1DE4, 0x1DE5, 0x1DE6, 0x1DFE, 0x20D0, 0x20D1,
	0x20D4, 0x20D5, 0x20D6, 0x20D7, 0x20DB, 0x20DC, 0x20E1, 0x20E7, 0x20E9, 0x20F0,
	0x2CEF, 0x2CF0, 0x2CF1, 0x2DE0, 0x2DE1, 0x2DE2, 0x2DE3, 0x2DE4, 0x2DE5, 0x2DE6,
	0x2DE7, 0x2DE8, 0x2DE9, 0x2DEA, 0x2DEB, 0x2DEC, 0x2DED, 0x2DEE, 0x2DEF, 0x2DF0,
	0x2DF1, 0x2DF2, 0x2DF3, 0x2DF4, 0x2DF5, 0x2DF6, 0x2DF7, 0x2DF8, 0x2DF9, 0x2DFA,
	0x2DFB, 0x2DFC, 0x2DFD, 0x2DFE, 0x2DFF, 0xA66F, 0xA67C, 0xA67D, 0xA6F0, 0xA6F1,
	0xA8E0, 0xA8E1, 0xA8E2, 0xA8E3, 0xA8E4, 0xA8E5, 0xA8E6, 0xA8E7, 0xA8E8, 0xA8E9,
	0xA8EA, 0xA8EB, 0xA8EC, 0xA8ED, 0xA8EE, 0xA8EF, 0xA8F0, 0xA8F1, 0xAAB0, 0xAAB2,
	0xAAB3, 0xAAB7, 0xAAB8, 0xAABE, 0xAABF, 0xAAC1, 0xFE20, 0xFE21, 0xFE22, 0xFE23,
	0xFE24, 0xFE25, 0xFE26, 0x10A0F, 0x10A38, 0x1D185, 0x1D186, 0x1D187, 0x1D188, 0x1D189,
	0x1D1AA, 0x1D1AB, 0x1D1AC, 0x1D1AD, 0x1D242, 0x1D243, 0x1D244,
}
