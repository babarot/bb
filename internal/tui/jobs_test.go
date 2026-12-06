package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/tfx/internal/engine"
	"github.com/babarot/tfx/internal/model"
	"github.com/babarot/tfx/internal/tui/keymap"
)

// key gives m each key through Update, as the program does: a question
// that waits for a popup to close is asked then.
func keys(m *Model, ks ...string) {
	for _, k := range ks {
		// Update would also start the status line's tick, which a test
		// does not wait for.
		cmd := m.key(keyOf(k))
		m.askNext()
		run(m, cmd)
	}
}

// jobEvent sends m the state of a job.
func jobEvent(m *Model, j engine.Job) {
	m.Update(eventMsg(engine.Event{Job: &j}))
}

func withTrash(s *Settings) { s.Trash = []string{"gomi", "{paths}"} }

// Copy and move act on the file under the cursor, or on the marked files
// and those only, toward the other pane; the marks are then cleared.
func TestCopyAndMove(t *testing.T) {
	m, f := loaded(t)
	m.panes[1].tab().path = "/other"
	keys(m, "c")
	if len(f.started) != 1 || !slices.Equal(f.started[0].Sources, []string{"/home/me/src/tfx/docs"}) || f.started[0].Dest != "/other" || f.started[0].Kind != engine.JobCopy {
		t.Fatalf("copy: %+v", f.started)
	}
	keys(m, "down", "space", "space", "m")
	if len(f.started) != 2 || !slices.Equal(f.started[1].Sources, []string{"/home/me/src/tfx/src", "/home/me/src/tfx/bin"}) || f.started[1].Kind != engine.JobMove {
		t.Fatalf("move: %+v", f.started[1])
	}
	if len(m.panes[0].tab().marks) != 0 {
		t.Error("the marks stay")
	}
	if !strings.Contains(screen(m), "moving 2 items to /other") {
		t.Errorf("not told:\n%s", screen(m))
	}
}

// Without a trash command, the trash key does nothing but say so and
// name the key that deletes for good.
func TestTrashKey(t *testing.T) {
	m, f := loaded(t)
	keys(m, "d")
	if len(f.started) != 0 || !strings.Contains(screen(m), "no [trash] command is set; D deletes for good") {
		t.Fatalf("started %v:\n%s", f.started, screen(m))
	}
	m, f = loaded(t, withTrash)
	keys(m, "space", "d")
	if len(f.started) != 1 || f.started[0].Kind != engine.JobTrash || f.started[0].Dest != "/home/me/src/tfx" {
		t.Fatalf("trash: %+v", f.started)
	}
}

// Delete asks first, and only its key says yes: not enter, not a click.
func TestDeleteAsks(t *testing.T) {
	m, f := loaded(t)
	keys(m, "space", "D")
	if _, ok := m.pop.(*confirmPopup); !ok || !strings.Contains(screen(m), "cannot be undone") {
		t.Fatalf("not asked:\n%s", screen(m))
	}
	keys(m, "enter")
	x, y := find(t, m, "y delete")
	click(m, x, y)
	if len(f.started) != 0 {
		t.Fatal("deleted without the key")
	}
	if m.pop == nil {
		// The click closed it, being on its foot; ask again.
		keys(m, "D")
	}
	keys(m, "esc")
	if len(f.started) != 0 || len(m.panes[0].tab().marks) != 1 {
		t.Fatal("esc deleted, or cleared the marks")
	}
	keys(m, "D", "y")
	if len(f.started) != 1 || f.started[0].Kind != engine.JobDelete || len(m.panes[0].tab().marks) != 0 {
		t.Fatalf("delete: %+v, marks %v", f.started, m.panes[0].tab().marks)
	}
}

// A file in the way is asked about, once no other popup is open; esc puts
// the question aside, and the jobs list asks it again.
func TestConflict(t *testing.T) {
	m, f := loaded(t)
	keys(m, "?")
	q := &engine.Question{Src: "/a/x.txt", Dst: "/b/x.txt",
		SrcWas: model.Identity{Exists: true, Size: 10, ModTime: clock},
		DstWas: model.Identity{Exists: true, Size: 5, ModTime: clock.Add(-time.Hour)}}
	jobEvent(m, engine.Job{ID: 7, Spec: engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/a/x.txt"}, Dest: "/b"}, State: engine.JobAsking, Question: q})
	if _, ok := m.pop.(*helpPopup); !ok {
		t.Fatal("the question took the place of the open popup")
	}
	keys(m, "esc")
	if _, ok := m.pop.(*conflictPopup); !ok {
		t.Fatalf("not asked:\n%s", screen(m))
	}
	s := screen(m)
	for _, want := range []string{"x.txt is already there", "(newer)", "o overwrite", "s skip", "r keep both", "x stop"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q not shown:\n%s", want, s)
		}
	}
	keys(m, "esc")
	if m.pop != nil {
		t.Fatal("esc did not put it aside")
	}
	if !strings.Contains(screen(m), "asks: a file is in the way, J") {
		t.Errorf("the job list does not say it asks:\n%s", screen(m))
	}
	keys(m, "J", "enter")
	if _, ok := m.pop.(*conflictPopup); !ok {
		t.Fatalf("the jobs list did not ask again:\n%s", screen(m))
	}
	keys(m, "o")
	if f.answers[7] != engine.Overwrite || m.pop != nil {
		t.Errorf("answers %v", f.answers)
	}
	// The same file asked again, after it was taken meanwhile, is asked.
	jobEvent(m, engine.Job{ID: 7, Spec: engine.JobSpec{Kind: engine.JobCopy}, State: engine.JobRunning})
	jobEvent(m, engine.Job{ID: 7, Spec: engine.JobSpec{Kind: engine.JobCopy}, State: engine.JobAsking, Question: q})
	if _, ok := m.pop.(*conflictPopup); !ok {
		t.Error("asked again, it is not shown")
	}
	keys(m, "x")
	if f.answers[7] != engine.StopJob {
		t.Errorf("x answered %v", f.answers[7])
	}
}

// A click never answers a question.
func TestConflictTakesNoClick(t *testing.T) {
	m, f := loaded(t)
	jobEvent(m, engine.Job{ID: 1, Spec: engine.JobSpec{Kind: engine.JobCopy}, State: engine.JobAsking,
		Question: &engine.Question{Src: "/a/x", Dst: "/b/x"}})
	x, y := find(t, m, "o overwrite")
	click(m, x, y)
	if len(f.answers) != 0 {
		t.Errorf("a click answered: %v", f.answers)
	}
}

// The end of a job is told; what failed is tried again by the retry key.
func TestJobEnd(t *testing.T) {
	m, f := loaded(t)
	keys(m, "c")
	jobEvent(m, engine.Job{ID: 1, Spec: f.started[0], State: engine.JobRunning, Bytes: 50, Total: 200})
	if s := screen(m); !strings.Contains(s, `│ copy    "docs"`) || !strings.Contains(s, "━  25%      -/s ·  -:-- left │") || len(m.activities()) != 0 {
		t.Errorf("progress not in the job list:\n%s", screen(m))
	}
	jobEvent(m, engine.Job{ID: 1, Spec: f.started[0], State: engine.JobDone,
		Failed: []engine.Failure{{Source: "/home/me/src/tfx/docs", Err: errors.New("no room")}}})
	if !strings.Contains(screen(m), "copy: 1 failed: docs: no room · R tries again") {
		t.Errorf("the failure is not told:\n%s", screen(m))
	}
	keys(m, "R")
	if !slices.Equal(f.retried, []uint64{1}) {
		t.Fatalf("retried %v", f.retried)
	}
	reloads := f.reloads
	keys(m, "R")
	if len(f.retried) != 1 || f.reloads != reloads+1 {
		t.Error("retry tried the same job twice, or did not read the pane again")
	}
}

// Quitting with a job running asks first, and stops it.
func TestQuitWithJobs(t *testing.T) {
	m, f := loaded(t)
	keys(m, "c")
	jobEvent(m, engine.Job{ID: 1, Spec: f.started[0], State: engine.JobRunning})
	if quits(m.key(keyOf("q"))) {
		t.Fatal("quit with a job running without asking")
	}
	if !strings.Contains(screen(m), "a job is running") {
		t.Fatalf("not asked:\n%s", screen(m))
	}
	if !quits(m.key(keyOf("y"))) || !slices.Equal(f.stopped, []uint64{1}) {
		t.Errorf("stopped %v", f.stopped)
	}
	m, _ = loaded(t)
	keys(m, "c")
	jobEvent(m, engine.Job{ID: 1, State: engine.JobRunning})
	m.key(keyOf("ctrl+c"))
	if !quits(m.key(keyOf("ctrl+c"))) {
		t.Error("a second ctrl+c does not quit")
	}
}

// mkdir makes the directory typed, in the active pane's directory.
func TestMkdir(t *testing.T) {
	m, f := loaded(t)
	keys(m, "K", "n", "e", "w", "enter")
	if len(f.started) != 1 || f.started[0].Kind != engine.JobMkdir || f.started[0].Dest != "/home/me/src/tfx/new" || m.pop != nil {
		t.Fatalf("mkdir: %+v", f.started)
	}
	keys(m, "K", ".", ".", "enter")
	if len(f.started) != 1 || m.pop == nil {
		t.Error("an impossible name was taken")
	}
}

// The files this run is writing are not shown; those another run left are
// marked, and told of once.
func TestLeftFiles(t *testing.T) {
	m, f := loaded(t, func(s *Settings) { s.Run = "abcd" })
	result(m, f, leftView, file("a", 1), file(".tfx-tmp-abcd-1", 1), file(".tfx-tmp-ffff-3", 1), file(".tfx-old-abcd-2", 1))
	s := screen(m)
	if strings.Contains(s, ".tfx-tmp-abcd-1") {
		t.Errorf("this run's file is shown:\n%s", s)
	}
	if strings.Count(s, "(left by tfx)") != 2 || !strings.Contains(s, "left by a stopped tfx") {
		t.Errorf("the files left are not marked:\n%s", s)
	}
}

var _ = tea.Quit

// The job list is a share of the screen, kept between a least and a most
// width, and keeps its width while jobs end.
func TestJobListWidth(t *testing.T) {
	long := "Summer Trip 2026 - Day 03 (Kyoto Station) - full uncut master.mp4"
	for _, c := range []struct{ screen, want int }{{80, 44}, {100, 45}, {140, 63}, {200, 72}} {
		m, _ := loaded(t)
		m.Update(tea.WindowSizeMsg{Width: c.screen, Height: 24})
		jobEvent(m, engine.Job{ID: 1, Spec: engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/a/" + long}, Dest: "/b"}, State: engine.JobRunning, Bytes: 1, Total: 4})
		jobEvent(m, engine.Job{ID: 2, Spec: engine.JobSpec{Kind: engine.JobMove, Sources: []string{"/a/x", "/a/y"}, Dest: "/b"}, State: engine.JobRunning, Items: 1, ItemsTotal: 2})
		jl := m.drawJobList()
		if w := ansi.StringWidth(jl[0]); w != c.want {
			t.Errorf("on %d cells, the list is %d wide, want %d", c.screen, w, c.want)
		}
		for _, l := range jl {
			if w := ansi.StringWidth(l); w != c.want {
				t.Errorf("a line %d wide in a list %d wide: %q", w, c.want, ansi.Strip(l))
			}
		}
		// A long name is cut in its middle, keeping its extension, and is
		// quoted; a count of items is not.
		if s := ansi.Strip(strings.Join(jl, "\n")); !strings.Contains(s, `"Summer Trip`) || !strings.Contains(s, `master.mp4"`) || !strings.Contains(s, "…") || strings.Contains(s, `"2 items"`) {
			t.Errorf("on %d cells:\n%s", c.screen, s)
		}
		jobEvent(m, engine.Job{ID: 1, Spec: engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/a/" + long}, Dest: "/b"}, State: engine.JobDone})
		if jl := m.drawJobList(); ansi.StringWidth(jl[0]) != c.want {
			t.Errorf("on %d cells, the list changed its width as a job ended", c.screen)
		}
	}
}

func TestCutMiddle(t *testing.T) {
	for _, c := range []struct {
		s          string
		w          int
		head, tail string
		cut        bool
	}{
		{"short.txt", 20, "short.txt", "", false},
		{"Summer Trip 2026 - Day 03 (Kyoto Station).mp4", 30, "Summer Trip 2026 - ", "ation).mp4", true},
		{"夏休み 京都 3日目 ダイジェスト版.mov", 20, "夏休み 京", "スト版.mov", true},
		{"no extension at all here", 12, "no ext", " here", true},
	} {
		head, tail, cut := cutMiddle(c.s, c.w)
		if head != c.head || tail != c.tail || cut != c.cut {
			t.Errorf("cutMiddle(%q, %d) = %q, %q, %v; want %q, %q, %v", c.s, c.w, head, tail, cut, c.head, c.tail, c.cut)
		}
		if cut && ansi.StringWidth(head)+1+ansi.StringWidth(tail) > c.w {
			t.Errorf("cutMiddle(%q, %d) is wider than %d", c.s, c.w, c.w)
		}
	}
}

// The list of jobs shows only the keys that do something to the job
// chosen, and stops a job on a second press of the stop key, soon after
// the first and on the same job.
func TestJobsPopupStop(t *testing.T) {
	m, f := loaded(t)
	now := clock
	m.now = func() time.Time { return now }
	sp := func(src string) engine.JobSpec {
		return engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/a/" + src}, Dest: "/b"}
	}
	jobEvent(m, engine.Job{ID: 1, Spec: sp("old"), State: engine.JobDone})
	jobEvent(m, engine.Job{ID: 2, Spec: sp("asks"), State: engine.JobAsking, Question: &engine.Question{Src: "/a/asks", Dst: "/b/asks"}})
	keys(m, "esc") // the question put aside
	jobEvent(m, engine.Job{ID: 3, Spec: sp("runs"), State: engine.JobRunning, Bytes: 1, Total: 4})
	keys(m, "J")
	foot := func() string { return m.popupFoot(m.pop.spec(m)) }
	// The latest first: runs, asks, old.
	if got := foot(); strings.Contains(got, "answer") || !strings.Contains(got, "x stop") {
		t.Errorf("on a running job: %q", got)
	}
	keys(m, "x")
	if len(f.stopped) != 0 || !strings.Contains(foot(), "x again to stop") {
		t.Fatalf("one press stopped %v, foot %q", f.stopped, foot())
	}
	keys(m, "x")
	if !slices.Equal(f.stopped, []uint64{3}) {
		t.Fatalf("two presses stopped %v", f.stopped)
	}

	// A second press too late, or on another job, is a first press again.
	f.stopped = nil
	keys(m, "j")
	if got := foot(); !strings.Contains(got, "enter answer") || !strings.Contains(got, "x stop") {
		t.Errorf("on a job that asks: %q", got)
	}
	keys(m, "x")
	now = now.Add(stopAgainWithin)
	if got := foot(); !strings.Contains(got, "x stop") || strings.Contains(got, "again") {
		t.Errorf("after the wait: %q", got)
	}
	keys(m, "x", "k", "x")
	if len(f.stopped) != 0 {
		t.Errorf("a late press or a press on another job stopped %v", f.stopped)
	}

	keys(m, "j", "j")
	if got := foot(); strings.Contains(got, "answer") || strings.Contains(got, "stop") {
		t.Errorf("on an ended job: %q", got)
	}
	keys(m, "x", "x", "enter")
	if len(f.stopped) != 0 || m.pop == nil {
		t.Errorf("an ended job took keys: stopped %v", f.stopped)
	}
}

// A job asked to stop says so until it ends, in the job list, in the list
// of jobs and on the status line, and takes no stop key meanwhile.
func TestJobStopping(t *testing.T) {
	m, f := loaded(t)
	spec := engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/a/x.mp4"}, Dest: "/b"}
	run := engine.Job{ID: 1, Spec: spec, State: engine.JobRunning, Bytes: 1, Total: 4}
	jobEvent(m, run)
	before := ansi.Strip(m.drawJobList()[2])
	keys(m, "J", "x", "x")
	if !strings.Contains(m.pop.spec(m).list.items[0].note, "stopping…") || strings.Contains(m.popupFoot(m.pop.spec(m)), "stop") {
		t.Errorf("the list of jobs: %+v, foot %q", m.pop.spec(m).list.items, m.popupFoot(m.pop.spec(m)))
	}
	keys(m, "x", "x")
	if !slices.Equal(f.stopped, []uint64{1}) {
		t.Errorf("stopped %v", f.stopped)
	}
	keys(m, "esc")
	jobEvent(m, run) // it goes on a while
	after := ansi.Strip(m.drawJobList()[2])
	if !strings.Contains(after, "stopping…") || ansi.StringWidth(after) != ansi.StringWidth(before) ||
		strings.Count(after, "━")+strings.Count(after, "╸") != strings.Count(before, "━")+strings.Count(before, "╸") {
		t.Errorf("while stopping:\n%s\nbefore:\n%s", after, before)
	}
	if as := m.jobActivities(); len(as) != 1 || !strings.HasSuffix(as[0], ": stopping…") {
		t.Errorf("status line: %q", as)
	}
	jobEvent(m, engine.Job{ID: 1, Spec: spec, State: engine.JobStopped})
	if len(m.stopping) != 0 || m.drawJobList() != nil {
		t.Errorf("an ended job is still stopping: %v", m.stopping)
	}

	// Stopped from its question, it is stopping too.
	jobEvent(m, engine.Job{ID: 2, Spec: spec, State: engine.JobAsking, Question: &engine.Question{Src: "/a/x.mp4", Dst: "/b/x.mp4"}})
	keys(m, "x")
	if f.answers[2] != engine.StopJob || !strings.Contains(strings.Join(m.drawJobList(), "\n"), "stopping…") {
		t.Errorf("stopped from its question: %v\n%s", f.answers, strings.Join(m.drawJobList(), "\n"))
	}
}

// The bottom of the job list says the key that opens the list of jobs, as
// it is bound; a click on a job opens the list of jobs on it.
func TestJobListHintAndClick(t *testing.T) {
	spec := func(src string) engine.JobSpec {
		return engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/a/" + src}, Dest: "/b"}
	}
	km, problems := keymap.Apply(keymap.Default(), map[string][]string{"jobs": {"ctrl+j"}})
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	for _, c := range []struct {
		km   keymap.Map
		want string
	}{{keymap.Default(), "─ J stop · answer ─╯"}, {km, "─ ctrl+j stop · answer ─╯"}} {
		m, _ := start(t, c.km, 100, 24)
		jobEvent(m, engine.Job{ID: 1, Spec: spec("one"), State: engine.JobRunning, Bytes: 1, Total: 4})
		jobEvent(m, engine.Job{ID: 2, Spec: spec("two"), State: engine.JobRunning, Bytes: 1, Total: 4})
		jl := m.drawJobList()
		if got := ansi.Strip(jl[len(jl)-1]); !strings.HasSuffix(got, c.want) {
			t.Errorf("the bottom: %q, want %q", got, c.want)
		}
	}

	m, _ := loaded(t)
	jobEvent(m, engine.Job{ID: 1, Spec: spec("one"), State: engine.JobRunning, Bytes: 1, Total: 4})
	jobEvent(m, engine.Job{ID: 2, Spec: spec("two"), State: engine.JobRunning, Bytes: 1, Total: 4})
	x, y := find(t, m, `"one"`)
	click(m, x, y+1) // its second line
	p, ok := m.pop.(*jobsPopup)
	if !ok {
		t.Fatalf("a click did not open the list of jobs:\n%s", screen(m))
	}
	if js := m.shownJobs(); js[p.sel].ID != 1 {
		t.Errorf("the list of jobs is on job %d", js[p.sel].ID)
	}
}

// A job stopped says how far it went when it has more than one item.
func TestJobStoppedSaysHowFar(t *testing.T) {
	m, _ := loaded(t)
	spec := engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/a/x"}, Dest: "/b"}
	jobEvent(m, engine.Job{ID: 1, Spec: spec, State: engine.JobStopped, Items: 3, ItemsTotal: 12})
	if !strings.Contains(screen(m), "copy stopped after 3 of 12 items") {
		t.Errorf("not said:\n%s", screen(m))
	}
	m, _ = loaded(t)
	jobEvent(m, engine.Job{ID: 1, Spec: spec, State: engine.JobStopped, ItemsTotal: 1})
	if s := screen(m); !strings.Contains(s, "copy stopped ") || strings.Contains(s, "after") {
		t.Errorf("one item:\n%s", s)
	}
}

// The list of jobs draws each job in two rows; the keys, the wheel and a
// click move it by jobs, and never show half of one.
func TestJobsPopupRows(t *testing.T) {
	m, _ := start(t, keymap.Default(), 100, 30)
	for i := range 20 {
		id := uint64(i + 1)
		jobEvent(m, engine.Job{ID: id, Spec: engine.JobSpec{Kind: engine.JobCopy, Sources: []string{fmt.Sprintf("/a/file-%02d", id)}, Dest: "/b"}, State: engine.JobDone})
	}
	keys(m, "J")
	sp := m.pop.spec(m)
	rows := m.popupRows(sp)
	if rows%2 != 0 || rows > popupMaxRows {
		t.Fatalf("%d rows", rows)
	}
	s := screen(m)
	if strings.Count(s, `"file-`) != rows/2 || strings.Count(s, "│         copied") != rows/2 {
		t.Errorf("%d rows show:\n%s", rows, s)
	}
	keys(m, "G")
	if s := screen(m); !strings.Contains(s, `"file-01"`) || strings.Contains(s, `"file-20"`) {
		t.Errorf("the last job is not shown at the bottom:\n%s", s)
	}
	keys(m, "g")
	// A click on the second row of the third job chooses it.
	x, y := find(t, m, `"file-18"`)
	click(m, x, y+1)
	p, ok := m.pop.(*jobsPopup)
	if !ok {
		t.Fatal("the list of jobs closed")
	}
	if js := m.shownJobs(); js[p.sel].ID != 18 {
		t.Errorf("the click chose job %d", js[p.sel].ID)
	}
	// A turn of the wheel, three rows, moves by two jobs either way.
	m.mouse(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
	if p.top != 2 {
		t.Errorf("the wheel down scrolled to job %d", p.top)
	}
	m.mouse(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelUp})
	if p.top != 0 {
		t.Errorf("the wheel up scrolled to job %d", p.top)
	}
}

// The arrows of the scrollbar of the list of jobs move it by a job.
func TestJobsPopupScrollbarArrows(t *testing.T) {
	m, _ := start(t, keymap.Default(), 100, 30)
	for i := range 20 {
		id := uint64(i + 1)
		jobEvent(m, engine.Job{ID: id, Spec: engine.JobSpec{Kind: engine.JobCopy, Sources: []string{fmt.Sprintf("/a/file-%02d", id)}, Dest: "/b"}, State: engine.JobDone})
	}
	keys(m, "J")
	m.render()
	p, ok := m.pop.(*jobsPopup)
	if !ok {
		t.Fatal("no list of jobs")
	}
	b := m.box
	down := b.y + b.listAt + b.rows - 1
	click(m, b.x+b.width-2, down)
	click(m, b.x+b.width-2, down)
	if p.top != 2 {
		t.Errorf("two clicks on ↓ scrolled to job %d", p.top)
	}
	click(m, b.x+b.width-2, b.y+b.listAt)
	if p.top != 1 {
		t.Errorf("a click on ↑ scrolled to job %d", p.top)
	}
}

// A job not ended is in the list of jobs however many jobs came after it,
// and a click on it in the job list chooses it there.
func TestOldRunningJobIsShown(t *testing.T) {
	m, _ := loaded(t)
	spec := func(src string) engine.JobSpec {
		return engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/a/" + src}, Dest: "/b"}
	}
	jobEvent(m, engine.Job{ID: 1, Spec: spec("long"), State: engine.JobRunning, Bytes: 1, Total: 4})
	for i := range maxJobsShown + 5 {
		jobEvent(m, engine.Job{ID: uint64(i + 2), Spec: spec("short"), State: engine.JobDone})
	}
	js := m.shownJobs()
	if len(js) != maxJobsShown+1 || js[len(js)-1].ID != 1 {
		t.Fatalf("%d jobs shown, the last %d", len(js), js[len(js)-1].ID)
	}
	x, y := find(t, m, `"long"`)
	click(m, x, y)
	if p, ok := m.pop.(*jobsPopup); !ok || m.shownJobs()[p.sel].ID != 1 {
		t.Errorf("the click did not choose the running job")
	}
}

// Dragging the thumb of the list of jobs to a row keeps it at one place,
// whatever it showed before.
func TestJobsPopupDragIsSteady(t *testing.T) {
	m, _ := start(t, keymap.Default(), 100, 30)
	for i := range 20 {
		id := uint64(i + 1)
		jobEvent(m, engine.Job{ID: id, Spec: engine.JobSpec{Kind: engine.JobCopy, Sources: []string{fmt.Sprintf("/a/file-%02d", id)}, Dest: "/b"}, State: engine.JobDone})
	}
	keys(m, "J")
	m.render()
	p, ok := m.pop.(*jobsPopup)
	if !ok {
		t.Fatal("no list of jobs")
	}
	s := m.popupScroller(m.pop.spec(m))
	for first := range s.total {
		s.set(first)
		once := p.top
		s = m.popupScroller(m.pop.spec(m))
		s.set(first)
		if p.top != once {
			t.Errorf("row %d: job %d, then %d", first, once, p.top)
		}
		s = m.popupScroller(m.pop.spec(m))
	}
}
