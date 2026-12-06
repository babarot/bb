package tui

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/babarot/tfx/internal/engine"
	"github.com/babarot/tfx/internal/model"
)

func init() { previewDelay = 0 }

// settle runs what the preview starts, as the program would, until it
// starts nothing more. The commands of other parts (ticks, the engine's
// events) are not run.
func settle(m *Model) {
	queue := []tea.Cmd{m.syncPreview()}
	for n := 0; len(queue) > 0 && n < 100; n++ {
		cmd := queue[0]
		queue = queue[1:]
		if cmd == nil {
			continue
		}
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case peekedMsg, encodedMsg:
			m.update(msg)
			queue = append(queue, m.syncPreview())
		}
	}
}

func pngData(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: uint8(x * 255 / w), G: uint8(y * 255 / h), B: 180, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// previewed is a screen with the preview on, the cursor on README.md.
func previewed(t *testing.T, opts ...startOpt) (*Model, *fakeEngine) {
	t.Helper()
	m, f := loaded(t, opts...)
	f.files = map[string][]byte{
		"/home/me/src/tfx/README.md": []byte("# tfx\n\nA two-pane file manager.\n\n```go\nfunc main() {}\n```\n"),
		"/home/me/src/tfx/build.sh":  []byte("#!/bin/sh\necho \"\x1b[2Jcleared\"\n"),
		"/home/me/src/tfx/がぎ.txt":  {0, 1, 2, 'a', 0xff}, // NFD, as on the disk
	}
	press(m, "v", "G", "k", "k", "k")
	settle(m)
	return m, f
}

func TestPreview(t *testing.T) {
	m, _ := previewed(t)
	s := screen(m)
	for _, want := range []string{"README.md ─", "# tfx", "A two-pane file manager.", "func main() {}"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q not shown:\n%s", want, s)
		}
	}
	// Every cell keeps the theme's colors, past the text too.
	if strings.Contains(m.render(), "\x1b[m ") {
		t.Error("cells in the terminal's colors")
	}
	// The preview takes the other pane's place; the active pane stays.
	if strings.Count(s, "╭ ~/src/tfx") != 1 {
		t.Errorf("the other pane is still drawn:\n%s", s)
	}
	// A file cannot drive the terminal through the preview.
	press(m, "g", "j", "j", "j", "j")
	settle(m)
	if r := m.render(); strings.Contains(r, "\x1b[2J") || !strings.Contains(screen(m), "^[[2Jcleared") {
		t.Errorf("the escape in the file reached the screen:\n%s", screen(m))
	}
	// A binary file as hex; a directory says so.
	press(m, "G")
	settle(m)
	if !strings.Contains(screen(m), "00000000  00 01 02 61 ff") {
		t.Errorf("no hex:\n%s", screen(m))
	}
	press(m, "g", "j")
	settle(m)
	if !strings.Contains(screen(m), "docs/ is a directory") {
		t.Errorf("the directory is not said:\n%s", screen(m))
	}
	press(m, "v")
	if strings.Contains(screen(m), "is a directory") {
		t.Error("v did not close the preview")
	}
}

// A preview read for a file the cursor has left is not shown.
func TestPreviewDropsAStaleRead(t *testing.T) {
	m, f := loaded(t)
	f.files = map[string][]byte{"/home/me/src/tfx/README.md": []byte("readme"), "/home/me/src/tfx/build.sh": []byte("build")}
	press(m, "v", "G", "k", "k", "k")
	stale := m.syncPreview() // reads README.md
	press(m, "k", "k", "k", "k")
	settle(m) // reads build.sh
	run(m, stale)
	if s := screen(m); strings.Contains(s, "readme") || !strings.Contains(s, "build") {
		t.Errorf("the stale read is shown:\n%s", s)
	}
}

func TestPreviewGolden(t *testing.T) {
	for _, bg := range []string{"dark", "light"} {
		t.Run(bg, func(t *testing.T) {
			m, _ := previewed(t)
			if bg == "light" {
				m.Update(tea.BackgroundColorMsg{Color: lipgloss.Color("#eff1f5")})
			}
			golden(t, "preview-other-"+bg, m)
			m, _ = previewed(t, func(s *Settings) { s.PreviewSplit = true })
			if bg == "light" {
				m.Update(tea.BackgroundColorMsg{Color: lipgloss.Color("#eff1f5")})
			}
			golden(t, "preview-split-"+bg, m)
		})
	}
}

// The viewer shows the whole file over the panes, scrolls with the nav
// keys, and closes with esc.
func TestViewer(t *testing.T) {
	m, f := loaded(t)
	var text strings.Builder
	for i := range 100 {
		text.WriteString("line " + string(rune('a'+i%26)) + "\n")
	}
	f.files = map[string][]byte{"/home/me/src/tfx/README.md": []byte(text.String())}
	press(m, "G", "k", "k", "k", "enter")
	settle(m)
	if m.view == nil || !strings.Contains(screen(m), "line a") {
		t.Fatalf("not viewed:\n%s", screen(m))
	}
	press(m, "pgdown")
	if strings.Contains(plainLines(m)[2], "line a ") || m.view.top == 0 {
		t.Errorf("not scrolled:\n%s", screen(m))
	}
	press(m, "G")
	// The row says 4.0K, more than was read: a note says the text is cut.
	if m.view.top != 101-m.viewerRoom() || !strings.Contains(screen(m), "(the first 700B of 4.0K)") {
		t.Errorf("bottom: top %d", m.view.top)
	}
	press(m, "esc")
	if m.view != nil {
		t.Error("esc did not close it")
	}
	press(m, "enter")
	press(m, "q")
	if m.view != nil {
		t.Error("q did not close it")
	}
}

// On a terminal that draws images, an image is sent once for its size,
// drawn on placeholders, and taken away while a popup is open.
func TestKittyImages(t *testing.T) {
	m, f := loaded(t)
	var sent []string
	m.gfx = func(seq string) tea.Cmd { sent = append(sent, seq); return nil }
	m.Update(uv.CellSizeEvent{Width: 10, Height: 20})
	m.Update(uv.KittyGraphicsEvent{Options: kittyOptions(kittyQueryID), Payload: []byte("OK")})
	if !m.kitty {
		t.Fatal("the answer was not taken")
	}
	f.files = map[string][]byte{"/home/me/src/tfx/photo.heic": pngData(t, 200, 100)}
	press(m, "v", "G", "k", "k", "k", "k")
	settle(m)
	if len(sent) != 1 || !strings.HasPrefix(sent[0], "\x1b_G") || !strings.Contains(sent[0], "a=T") {
		t.Fatalf("sent %d: %q", len(sent), short(sent))
	}
	if r := m.render(); !strings.Contains(r, "\U0010EEEE") || !strings.Contains(screen(m), "200×100 pixels") {
		t.Errorf("no placeholders:\n%s", screen(m))
	}
	settle(m)
	if len(sent) != 1 {
		t.Errorf("sent again: %d", len(sent))
	}
	press(m, "?")
	settle(m)
	if len(sent) != 2 || !strings.Contains(sent[1], "a=d") || strings.Contains(m.render(), "\U0010EEEE") {
		t.Errorf("not taken away for the popup: %q", short(sent))
	}
	press(m, "esc")
	settle(m)
	if len(sent) != 3 || sent[2] != sent[0] {
		t.Errorf("not sent again after the popup: %q", short(sent))
	}
	// Another file takes the image away.
	press(m, "k")
	settle(m)
	if len(sent) != 4 || !strings.Contains(sent[3], "a=d") {
		t.Errorf("not taken away: %q", short(sent))
	}
	// The viewer's image goes when it closes, and the preview's when tfx
	// quits.
	press(m, "j", "enter")
	settle(m)
	n := len(sent)
	press(m, "esc")
	if len(sent) != n+1 || !strings.Contains(sent[n], "a=d") {
		t.Errorf("the viewer's image stays: %q", short(sent))
	}
	settle(m)
	n = len(sent)
	m.quit()
	if len(sent) != n+1 || !strings.Contains(sent[n], "a=d") {
		t.Errorf("the image stays after quitting: %q", short(sent))
	}
}

// Without the kitty protocol an image is drawn with half blocks.
func TestHalfBlockImages(t *testing.T) {
	m, f := loaded(t)
	f.files = map[string][]byte{"/home/me/src/tfx/photo.heic": pngData(t, 200, 100)}
	press(m, "v", "G", "k", "k", "k", "k")
	settle(m)
	if r := m.render(); !strings.Contains(r, "▀") || strings.Contains(r, "\x1b_G") {
		t.Errorf("no half blocks:\n%s", screen(m))
	}
}

func short(seqs []string) []string {
	out := make([]string, len(seqs))
	for i, s := range seqs {
		out[i] = s[:min(len(s), 30)]
	}
	return out
}

func kittyOptions(id int) kitty.Options { return kitty.Options{ID: id} }

// The wheel and the scrollbar scroll the preview and the viewer.
func TestPreviewMouse(t *testing.T) {
	m, f := loaded(t)
	var text strings.Builder
	for i := range 100 {
		text.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	f.files = map[string][]byte{"/home/me/src/tfx/README.md": []byte(text.String())}
	press(m, "v", "G", "k", "k", "k")
	settle(m)
	px, py, pw, ph := m.previewBox()
	m.render()
	m.mouse(tea.MouseWheelMsg{X: px + 5, Y: py + 3, Button: tea.MouseWheelDown})
	if m.preview.top == 0 || m.active != 0 {
		t.Errorf("the wheel did not scroll the preview: top %d", m.preview.top)
	}
	// The bottom arrow of the scrollbar.
	top := m.preview.top
	click(m, px+pw-2, py+ph-2)
	if m.preview.top != top+1 {
		t.Errorf("↓ did not scroll: %d, was %d", m.preview.top, top)
	}
	press(m, "enter")
	settle(m)
	m.render() // as the program draws after each message
	m.mouse(tea.MouseWheelMsg{X: 10, Y: 5, Button: tea.MouseWheelDown})
	if m.view.top == 0 {
		t.Error("the wheel did not scroll the viewer")
	}
	click(m, m.width-2, 2) // ↑
	click(m, m.width-2, 2)
	click(m, m.width-2, 2)
	if m.view.top != 0 {
		t.Errorf("↑ did not scroll the viewer: %d", m.view.top)
	}
}

// A file changed under the cursor is read again; a read whose file the
// cursor left is stopped.
func TestPreviewRereadsAndCancels(t *testing.T) {
	m, f := loaded(t)
	f.files = map[string][]byte{"/home/me/src/tfx/README.md": []byte("old")}
	press(m, "v", "G", "k", "k", "k")
	settle(m)
	f.files["/home/me/src/tfx/README.md"] = []byte("new")
	entries := fixture()
	for i := range entries {
		if entries[i].Name == "README.md" {
			entries[i].Size, entries[i].ModTime = 3, entries[i].ModTime.Add(time.Minute)
		}
	}
	// As result does, but leaving the read to settle, as the program
	// runs what Update returns.
	m.update(eventMsg{View: leftView, Gen: f.gens[leftView], Listing: model.Listing{Path: f.last(leftView), Volume: model.Volume{FSType: "apfs", MountPoint: "/"}, Entries: entries}})
	settle(m)
	if s := screen(m); !strings.Contains(s, "│new") {
		t.Errorf("the change is not shown:\n%s", s)
	}
	press(m, "k")
	first := m.syncPreview()
	press(m, "k")
	m.syncPreview()
	for _, msg := range msgs(first) {
		if _, ok := msg.(peekedMsg); ok {
			t.Error("the read for a file the cursor left was not stopped")
		}
	}
}

// msgs runs cmd and the commands it batches, and gives their messages.
func msgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if b, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, msgs(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

// Without 24-bit colors, or when the image cannot be encoded, an image is
// drawn in half blocks.
func TestImagesFallBack(t *testing.T) {
	m, f := loaded(t)
	m.gfx = func(string) tea.Cmd { t.Error("sent to the terminal"); return nil }
	m.Update(uv.KittyGraphicsEvent{Options: kittyOptions(kittyQueryID), Payload: []byte("OK")})
	m.Update(tea.ColorProfileMsg{}) // a profile other than 24-bit colors
	f.files = map[string][]byte{"/home/me/src/tfx/photo.heic": pngData(t, 200, 100)}
	press(m, "v", "G", "k", "k", "k", "k")
	settle(m)
	if !strings.Contains(m.render(), "▀") {
		t.Errorf("no half blocks:\n%s", screen(m))
	}
	m.lowColor = false
	m.gfx = func(seq string) tea.Cmd { return nil }
	m.encoded(encodedMsg{slot: &m.preview.slot, of: m.preview.cur, err: errors.New("no")})
	m.preview.slot = imageSlot{of: m.preview.cur, failed: true}
	settle(m)
	if !strings.Contains(m.render(), "▀") || strings.Contains(screen(m), "drawing…") {
		t.Errorf("a failed encode is not drawn:\n%s", screen(m))
	}
}

// More jobs than the body has room for end in a line that says how many
// more there are; the list stays inside the body.
func TestJobListCap(t *testing.T) {
	m, _ := loaded(t)
	for i := range 40 {
		id := uint64(i + 1)
		m.jobs[id] = engine.Job{ID: id, Spec: engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/home/me/src/tfx/docs"}, Dest: "/tmp"}, State: engine.JobRunning}
		m.jobOrder = append(m.jobOrder, id)
	}
	jl := m.drawJobList()
	// Each job takes two lines, so a line may be left over.
	if n := len(jl); n > m.bodyHeight()-2 || n < m.bodyHeight()-3 || !strings.Contains(ansi.Strip(jl[n-2]), "and 35 more, J") {
		t.Errorf("%d lines for a body of %d:\n%s", len(jl), m.bodyHeight(), strings.Join(jl, "\n"))
	}
}

// Closing the viewer while its scrollbar is dragged ends the drag.
func TestViewerClosedWhileDragged(t *testing.T) {
	m, f := loaded(t)
	f.files = map[string][]byte{"/home/me/src/tfx/README.md": []byte(strings.Repeat("line\n", 100))}
	press(m, "G", "k", "k", "k", "enter")
	settle(m)
	m.render()
	m.mouse(tea.MouseClickMsg{X: m.width - 2, Y: 8, Button: tea.MouseLeft})
	if m.drag == nil {
		t.Fatal("no drag on the track")
	}
	press(m, "esc")
	m.mouse(tea.MouseMotionMsg{X: m.width - 2, Y: 12, Button: tea.MouseLeft})
}
