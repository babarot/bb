package recording

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Clock is the time the demo runs at, and the files are dated before it.
var Clock = time.Date(2026, 11, 20, 18, 30, 0, 0, time.UTC)

// file is a made-up file: its path under the home, what it holds, and how
// long before Clock it was changed. A path ending in "/" is a directory.
type file struct {
	path string
	data string
	age  time.Duration
}

const readme = `# garden

A small tool that waters the plants on the balcony on time.

## Usage

    garden run --zone balcony
    garden status

The schedule is in garden.toml; the pump is on GPIO 17.
`

const mainGo = `package main

import (
	"fmt"
	"os"
	"time"
)

// zone is a place with plants and a valve.
type zone struct {
	Name  string
	Valve int
	Every time.Duration
}

func main() {
	zones := []zone{
		{Name: "balcony", Valve: 17, Every: 12 * time.Hour},
		{Name: "window", Valve: 27, Every: 24 * time.Hour},
	}
	for _, z := range zones {
		fmt.Printf("%-8s valve %d, every %v\n", z.Name, z.Valve, z.Every)
	}
	os.Exit(0)
}
`

const toml = `[pump]
gpio = 17

[[zone]]
name = "balcony"
every = "12h"

[[zone]]
name = "window"
every = "24h"
`

const memo = `# Shopping list

- potting soil, 14 L
- mesh for the bottom of the pots
- a new rose for the watering can
`

var files = []file{
	{path: "Documents/", age: 30 * 24 * time.Hour},
	{path: "Documents/tax-return-2026.pdf", data: "%PDF-1.7\n" + strings.Repeat("0", 180_000), age: 200 * 24 * time.Hour},
	{path: "Documents/shopping-list.md", data: memo, age: 3 * time.Hour},
	{path: "Documents/notes.txt", data: "the pump needs a new seal before winter\n", age: 9 * 24 * time.Hour},
	{path: "Downloads/", age: 2 * time.Hour},
	{path: "Downloads/seeds-catalog.pdf", data: "%PDF-1.7\n" + strings.Repeat("1", 2_400_000), age: 2 * time.Hour},
	{path: "Downloads/firmware-v2.1.bin", data: strings.Repeat("\x00\x7fELF", 300_000), age: 26 * time.Hour},
	{path: "Pictures/", age: 5 * 24 * time.Hour},
	{path: "src/", age: 40 * time.Minute},
	{path: "src/garden/", age: 40 * time.Minute},
	{path: "src/garden/README.md", data: readme, age: 4 * 24 * time.Hour},
	{path: "src/garden/main.go", data: mainGo, age: 40 * time.Minute},
	{path: "src/garden/garden.toml", data: toml, age: 6 * 24 * time.Hour},
	{path: "src/garden/go.mod", data: "module example.com/garden\n\ngo 1.26\n", age: 6 * 24 * time.Hour},
	{path: "src/garden/docs/", age: 4 * 24 * time.Hour},
	{path: "src/garden/docs/wiring.md", data: "# Wiring\n\nThe relay sits between the pump and GPIO 17.\n", age: 4 * 24 * time.Hour},
	{path: "backup/", age: 60 * 24 * time.Hour},
	{path: "todo.md", data: "- [ ] repot the basil\n- [x] fix the valve\n", age: 20 * time.Minute},
}

// Write writes the made-up home directory under root, which must be
// empty, dated before Clock.
func Write(root string) error {
	for _, f := range files {
		p := filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(f.path, "/")))
		if strings.HasSuffix(f.path, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(f.data), 0o644); err != nil {
			return err
		}
	}
	for i, name := range []string{"balcony.png", "basil.png", "tomato.png"} {
		b, err := picture(i)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, "Pictures", name), b, 0o644); err != nil {
			return err
		}
	}
	// Times last, children first, as writing in a directory changes its
	// time.
	for _, f := range slices.Backward(files) {
		p := filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(f.path, "/")))
		t := Clock.Add(-f.age)
		if strings.HasPrefix(f.path, "Pictures/") || f.path == "Pictures/" {
			continue
		}
		if err := os.Chtimes(p, t, t); err != nil {
			return err
		}
	}
	for i, name := range []string{"balcony.png", "basil.png", "tomato.png"} {
		t := Clock.Add(-time.Duration(5+i) * 24 * time.Hour)
		if err := os.Chtimes(filepath.Join(root, "Pictures", name), t, t); err != nil {
			return err
		}
	}
	t := Clock.Add(-5 * 24 * time.Hour)
	return os.Chtimes(filepath.Join(root, "Pictures"), t, t)
}

// picture is a small made-up picture: a gradient in one of three colors.
func picture(n int) ([]byte, error) {
	const w, h = 160, 100
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bases := []color.RGBA{{70, 130, 180, 255}, {60, 160, 90, 255}, {200, 70, 60, 255}}
	base := bases[n%len(bases)]
	for y := range h {
		for x := range w {
			k := float64(x+y) / float64(w+h)
			img.Set(x, y, color.RGBA{
				R: uint8(float64(base.R) * (0.4 + 0.6*k)),
				G: uint8(float64(base.G) * (0.4 + 0.6*k)),
				B: uint8(float64(base.B) * (0.4 + 0.6*k)),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	err := png.Encode(&buf, img)
	return buf.Bytes(), err
}
