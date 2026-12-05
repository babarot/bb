package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/bb/internal/engine"
	"github.com/babarot/bb/internal/model"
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
	if len(f.started) != 1 || !slices.Equal(f.started[0].Sources, []string{"/home/me/src/bb/docs"}) || f.started[0].Dest != "/other" || f.started[0].Kind != engine.JobCopy {
		t.Fatalf("copy: %+v", f.started)
	}
	keys(m, "down", "space", "space", "m")
	if len(f.started) != 2 || !slices.Equal(f.started[1].Sources, []string{"/home/me/src/bb/src", "/home/me/src/bb/bin"}) || f.started[1].Kind != engine.JobMove {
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
	if len(f.started) != 1 || f.started[0].Kind != engine.JobTrash || f.started[0].Dest != "/home/me/src/bb" {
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
	if !strings.Contains(screen(m), "asks, J") {
		t.Errorf("the status line does not say it asks:\n%s", screen(m))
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
	if !strings.Contains(screen(m), "│ copy docs 25%") || len(m.activities()) != 0 {
		t.Errorf("progress not in the job list:\n%s", screen(m))
	}
	jobEvent(m, engine.Job{ID: 1, Spec: f.started[0], State: engine.JobDone,
		Failed: []engine.Failure{{Source: "/home/me/src/bb/docs", Err: errors.New("no room")}}})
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
	if len(f.started) != 1 || f.started[0].Kind != engine.JobMkdir || f.started[0].Dest != "/home/me/src/bb/new" || m.pop != nil {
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
	result(m, f, leftView, file("a", 1), file(".bb-tmp-abcd-1", 1), file(".bb-tmp-ffff-3", 1), file(".bb-old-abcd-2", 1))
	s := screen(m)
	if strings.Contains(s, ".bb-tmp-abcd-1") {
		t.Errorf("this run's file is shown:\n%s", s)
	}
	if strings.Count(s, "(left by bb)") != 2 || !strings.Contains(s, "left by a stopped bb") {
		t.Errorf("the files left are not marked:\n%s", s)
	}
}

var _ = tea.Quit
