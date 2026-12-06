package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/babarot/tfx/internal/model"
)

// mountTable is a mount table with a volume of every kind.
func mountTable() []model.Volume {
	return []model.Volume{
		{MountPoint: "/", FSType: "apfs", Disk: "disk3", Size: 1000 << 30, Free: 150 << 30},
		{MountPoint: "/System/Volumes/Data", FSType: "apfs", Disk: "disk3", Hidden: true},
		{MountPoint: "/Volumes/T7", FSType: "apfs", Disk: "disk5", Size: 2000 << 30, Free: 400 << 30},
		{MountPoint: "/Volumes/SD", FSType: "exfat", Disk: "disk6", Size: 64 << 30, Free: 2 << 30},
		{MountPoint: "/Volumes/media", FSType: "smbfs", Network: true, Size: 28 << 40, Free: 12 << 40},
		{MountPoint: "/Volumes/image", FSType: "hfs", Disk: "disk7"},
	}
}

// drives is a loaded screen with the mount table and places, and the
// places it saves.
func drives(t *testing.T, places ...string) (*Model, *fakeEngine, *[][]string) {
	t.Helper()
	var saved [][]string
	m, f := loaded(t, func(s *Settings) {
		s.Places = places
		s.SavePlaces = func(ps []string) error { saved = append(saved, ps); return nil }
	})
	f.mounts = mountTable()
	return m, f, &saved
}

// chosen is the row under the list's cursor.
func chosen(t *testing.T, m *Model) driveRow {
	t.Helper()
	p, ok := m.pop.(*drivesPopup)
	if !ok {
		t.Fatal("the list of volumes is not open")
	}
	return m.driveRows(p)[p.sel]
}

// The list shows the volumes not hidden by kind, then the places, with
// the cursor on the volume of the active pane.
func TestDrivesList(t *testing.T) {
	m, _, _ := drives(t, "/home/me/src", "/Volumes/media/movies")
	press(m, "L")
	s := screen(m)
	order := []string{"this machine", " /  ", "other disks", "/Volumes/SD", "/Volumes/T7", "/Volumes/image", "network", "/Volumes/media ", "places", "~/src", "/Volumes/media/movies"}
	at := 0
	for _, w := range order {
		i := strings.Index(s[at:], w)
		if i < 0 {
			t.Fatalf("%q missing or out of order:\n%s", w, s)
		}
		at += i
	}
	if strings.Contains(s, "System/Volumes") {
		t.Errorf("a hidden volume is listed:\n%s", s)
	}
	if r := chosen(t, m); r.vol == nil || r.vol.MountPoint != "/" {
		t.Errorf("the cursor is on %+v; want /", r)
	}
	for _, w := range []string{"150G free", "both", "smbfs", "400G free"} {
		if !strings.Contains(s, w) {
			t.Errorf("%q not shown:\n%s", w, s)
		}
	}
	if !strings.Contains(s, "enter go · t new tab · a add here · esc close") {
		t.Errorf("foot:\n%s", s)
	}
}

// The cursor passes over the headings, by keys and to the ends.
func TestDrivesSkipHeadings(t *testing.T) {
	m, _, _ := drives(t, "/home/me/src")
	press(m, "L", "up")
	if r := chosen(t, m); r.vol == nil || r.vol.MountPoint != "/" {
		t.Errorf("up from the first volume: %+v", r)
	}
	press(m, "down")
	if r := chosen(t, m); r.vol == nil || r.vol.MountPoint != "/Volumes/SD" {
		t.Errorf("down past a heading: %+v", r)
	}
	press(m, "G")
	if r := chosen(t, m); r.place != "/home/me/src" {
		t.Errorf("bottom: %+v", r)
	}
	press(m, "g")
	if r := chosen(t, m); r.vol == nil || r.vol.MountPoint != "/" {
		t.Errorf("top: %+v", r)
	}
	// The nearest item that can be chosen, a heading passed over.
	l := &popupList{items: []listItem{{head: true}, {}, {head: true}, {}}}
	for _, tt := range []struct{ n, d, want int }{{0, 1, 1}, {0, -1, 1}, {2, 1, 3}, {2, -1, 1}, {9, 1, 3}} {
		if got := l.near(tt.n, tt.d); got != tt.want {
			t.Errorf("near(%d, %d) = %d; want %d", tt.n, tt.d, got, tt.want)
		}
	}
}

// Choosing a volume moves the active pane's tab there; new_tab opens a
// tab there instead.
func TestDrivesGo(t *testing.T) {
	m, f, _ := drives(t)
	press(m, "L", "down", "down", "down", "down")
	if r := chosen(t, m); r.vol == nil || r.vol.MountPoint != "/Volumes/media" {
		t.Fatalf("chosen %+v", r)
	}
	press(m, "enter")
	if m.pop != nil || f.last(leftView) != "/Volumes/media" || len(m.panes[0].tabs) != 1 {
		t.Errorf("enter: popup %v, opened %q, tabs %d", m.pop, f.last(leftView), len(m.panes[0].tabs))
	}
	result(m, f, leftView, dir("movies"))
	press(m, "L", "up", "up", "t")
	if m.pop != nil || f.last(leftView) != "/Volumes/T7" || len(m.panes[0].tabs) != 2 || m.panes[0].at != 1 {
		t.Errorf("t: popup %v, opened %q, tabs %d at %d", m.pop, f.last(leftView), len(m.panes[0].tabs), m.panes[0].at)
	}
	if m.panes[0].tabs[0].path != "/Volumes/media" {
		t.Errorf("the tab left: %s", m.panes[0].tabs[0].path)
	}
}

// The directory of the active pane is added to the places, once, and a
// place is removed; each change is kept.
func TestDrivesPlaces(t *testing.T) {
	m, _, saved := drives(t, "/home/me/src")
	press(m, "L", "a")
	if want := []string{"/home/me/src", "/home/me/src/tfx"}; !slices.Equal(m.places, want) || len(*saved) != 1 || !slices.Equal((*saved)[0], want) {
		t.Fatalf("added: %v, saved %v", m.places, *saved)
	}
	if r := chosen(t, m); r.place != "/home/me/src/tfx" {
		t.Errorf("the cursor is on %+v; want the place added", r)
	}
	s := screen(m)
	if strings.Contains(s, "a add here") || !strings.Contains(s, "d remove") {
		t.Errorf("foot after adding:\n%s", s)
	}
	press(m, "a")
	if len(m.places) != 2 {
		t.Errorf("added twice: %v", m.places)
	}
	press(m, "up", "d")
	if want := []string{"/home/me/src/tfx"}; !slices.Equal(m.places, want) || len(*saved) != 2 || !slices.Equal((*saved)[1], want) {
		t.Errorf("removed: %v, saved %v", m.places, *saved)
	}
	press(m, "d")
	if r := chosen(t, m); r.place != "" || len(m.places) != 0 {
		t.Errorf("after the last place: %+v %v", r, m.places)
	}
	if s := screen(m); !strings.Contains(s, "none yet; a adds") {
		t.Errorf("no place is not said:\n%s", s)
	}
}

// Saves that start out of order keep the latest places.
func TestPlacesSavedInOrder(t *testing.T) {
	m, _, saved := drives(t)
	m.places = []string{"/a"}
	first := m.savePlaces()
	m.places = []string{"/a", "/b"}
	second := m.savePlaces()
	run(m, second)
	run(m, first)
	if len(*saved) != 1 || !slices.Equal((*saved)[0], []string{"/a", "/b"}) {
		t.Errorf("saved %v", *saved)
	}
}

// A mount table that cannot be read is told of, and the places still
// show; one read after the list closed is dropped.
func TestDrivesUnread(t *testing.T) {
	m, f, _ := drives(t, "/home/me/src")
	f.mountsErr = errors.New("no table")
	press(m, "L")
	s := screen(m)
	if !strings.Contains(s, "mounts could not be read") || !strings.Contains(s, "~/src") {
		t.Errorf("unread:\n%s", s)
	}
	press(m, "esc")
	m.Update(mountsMsg{vols: mountTable()})
	if m.pop != nil {
		t.Error("a late mount table opened the list")
	}
}

// A path is on the longest mount point that holds it among those shown.
func TestVolumeAt(t *testing.T) {
	vs := shownVolumes(mountTable())
	for path, want := range map[string]string{
		"/home/me": "/", "/Volumes/T7/a": "/Volumes/T7", "/Volumes/T70": "/", "/Volumes/media": "/Volumes/media",
		"/Volumes/a.zip:/x": "/",
	} {
		if v := volumeAt(vs, path); v == nil || v.MountPoint != want {
			t.Errorf("volumeAt(%q) = %+v; want %s", path, v, want)
		}
	}
}
