package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/babarot/bb/internal/engine"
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
	if got := m.paceText(run(0)); got != "-/s · -:-- left" {
		t.Errorf("at the start: %q", got)
	}
	for i := 1; i <= 3; i++ {
		now = now.Add(time.Second)
		jobEvent(m, run(int64(i)*100*1024))
	}
	if got := m.paceText(run(300 * 1024)); got != "100.0K/s · 0:07 left" {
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
	if got := m.paceText(run(400 * 1024)); got != "100.0K/s · 0:06 left" {
		t.Errorf("after a question: %q", got)
	}

	// A job that sends nothing slows down at the ticks, smoothly.
	for range 3 {
		now = now.Add(time.Second)
		m.Update(tickMsg(now))
	}
	got := m.paceText(run(400 * 1024))
	if strings.HasPrefix(got, "100.0K/s") || strings.HasPrefix(got, "0B/s") {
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
	if got := m.paceText(m.jobs[1]); got != "10/s · 0:07 left" {
		t.Errorf("%q", got)
	}
}

func TestClockText(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "0:00", 7 * time.Second: "0:07", 83 * time.Second: "1:23", time.Hour + 2*time.Minute + 5*time.Second: "1:02:05",
	} {
		if got := clockText(d); got != want {
			t.Errorf("clockText(%v) = %q, want %q", d, got, want)
		}
	}
}
