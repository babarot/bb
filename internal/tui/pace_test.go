package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/tfx/internal/engine"
)

// A job's speed is measured from its events and the ticks while it runs,
// and its time left is guessed once it has run for a while; its waits are
// left out, and its pace is let go when it ends.
func TestJobPace(t *testing.T) {
	m, _ := loaded(t)
	now := clock
	m.now = func() time.Time { return now }
	spec := engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/a/x.mp4"}, Dest: "/b"}
	run := func(bytes int64) engine.Job {
		return engine.Job{ID: 1, Spec: spec, State: engine.JobRunning, Bytes: bytes, Total: 1000 * 1024}
	}
	jobEvent(m, run(0))
	if got := m.paceText(run(0)); got != "    -/s ·  -:-- left" {
		t.Errorf("at the start: %q", got)
	}
	for i := 1; i <= 3; i++ {
		now = now.Add(time.Second)
		jobEvent(m, run(int64(i)*100*1024))
	}
	if got := m.paceText(run(300 * 1024)); got != " 100K/s ·  0:07 left" {
		t.Errorf("after 3 seconds at 100K/s: %q", got)
	}

	// A wait is left out: the speed is measured again from when it goes on.
	jobEvent(m, engine.Job{ID: 1, Spec: spec, State: engine.JobAsking, Bytes: 300 * 1024, Total: 1000 * 1024})
	if got := m.paceText(m.jobs[1]); got != "" {
		t.Errorf("a job that asks has a pace: %q", got)
	}
	now = now.Add(time.Minute)
	jobEvent(m, run(300*1024))
	now = now.Add(time.Second)
	jobEvent(m, run(400*1024))
	if got := m.paceText(run(400 * 1024)); got != " 100K/s ·  0:06 left" {
		t.Errorf("after a question: %q", got)
	}

	// A job that sends nothing slows down at the ticks, smoothly.
	for range 3 {
		now = now.Add(time.Second)
		m.Update(tickMsg(now))
	}
	got := m.paceText(run(400 * 1024))
	if strings.HasPrefix(got, " 100K/s") || strings.HasPrefix(got, "    0B/s") {
		t.Errorf("a stalled job: %q", got)
	}

	jobEvent(m, engine.Job{ID: 1, Spec: spec, State: engine.JobDone, Bytes: 1000 * 1024, Total: 1000 * 1024})
	if len(m.paces) != 0 {
		t.Errorf("the pace of an ended job is kept: %v", m.paces)
	}
}

// A job with no bytes to count is measured by its items.
func TestJobPaceItems(t *testing.T) {
	m, _ := loaded(t)
	now := clock
	m.now = func() time.Time { return now }
	spec := engine.JobSpec{Kind: engine.JobTrash, Sources: []string{"/a/x", "/a/y"}, Dest: "/a"}
	for i := range 4 {
		jobEvent(m, engine.Job{ID: 1, Spec: spec, State: engine.JobRunning, Items: i * 10, ItemsTotal: 100})
		now = now.Add(time.Second)
	}
	if got := m.paceText(m.jobs[1]); got != "   10/s ·  0:07 left" {
		t.Errorf("%q", got)
	}
}

func TestPaceTexts(t *testing.T) {
	for secs, want := range map[float64]string{
		0: "0:00", 7: "0:07", 83: "1:23", 3599.4: "59:59", 3599.6: "1h00m", 3725: "1h02m", 35999: "9h59m", 36000: ">10h", 1e30: ">10h",
	} {
		if got := leftText(secs); got != want || len(got) > paceLeftWidth {
			t.Errorf("leftText(%v) = %q, want %q", secs, got, want)
		}
	}
	for n, want := range map[float64]string{
		0: "0B", 512: "512B", 999: "999B", 1000: "0.98K", 9.99 * 1024 * 1024: "9.99M", 94.8 * 1024 * 1024: "94.8M",
		111.3 * 1024 * 1024: "111M", 999.4 * 1024 * 1024: "999M", 1023.9 * 1024 * 1024: "1.00G", 9.996 * 1024 * 1024: "10.0M",
	} {
		if got := sizeText(n); got != want || len(got) > 5 {
			t.Errorf("sizeText(%v) = %q, want %q", n, got, want)
		}
	}
	for n, want := range map[float64]string{0: "0", 12: "12", 999: "999", 1200: "1.20K", 99960: "100K"} {
		if got := countText(n); got != want {
			t.Errorf("countText(%v) = %q, want %q", n, got, want)
		}
	}
}

// The bar keeps its length while the job runs: as its speed is measured,
// its time left guessed, and its speed and amount change their digits.
func TestJobBarKeepsItsLength(t *testing.T) {
	for _, screen := range []int{100, 140, 200} {
		m, _ := loaded(t)
		m.Update(tea.WindowSizeMsg{Width: screen, Height: 24})
		now := clock
		m.now = func() time.Time { return now }
		spec := engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/a/x.mp4"}, Dest: "/b"}
		bar := -1
		var bytes int64
		for i := range 12 {
			jobEvent(m, engine.Job{ID: 1, Spec: spec, State: engine.JobRunning, Bytes: bytes, Total: 3 << 30})
			l := ansi.Strip(m.drawJobList()[2])
			if n := strings.Count(l, "━") + strings.Count(l, "╸"); bar == -1 {
				bar = n
			} else if n != bar {
				t.Errorf("on %d cells, the bar is %d long at second %d, %d at first:\n%s", screen, n, i, bar, l)
			}
			now = now.Add(time.Second)
			bytes += int64(i*i) << 22 // speeds of 0B/s to some hundred M/s, short of the total
		}
	}
}
