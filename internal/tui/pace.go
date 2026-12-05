package tui

import (
	"fmt"
	"math"
	"time"

	"github.com/babarot/bb/internal/engine"
)

// The pace of a job, as the job list shows it: how fast it goes and the
// time it has left. The engine says how much is done; the screen measures
// when, so the engine keeps no clock for it.
//
// The speed is measured over a second at least and smoothed, so that the
// time left does not leap about with a network volume whose speed comes
// and goes; it follows a lasting change within some seconds. The time a
// job waits for another or asks the user is left out: it says nothing of
// how fast the job goes.

const (
	// paceGap is the least time between two measures of a job's speed.
	paceGap = time.Second
	// paceSmooth is how slowly the speed shown follows the speed measured:
	// the time constant of the smoothing.
	paceSmooth = 5 * time.Second
	// paceWarm is how long a job runs before its time left is guessed: at
	// the start the speed tells little.
	paceWarm = 3 * time.Second
	// paceMaxLeft is the longest time left shown; a longer guess, as when
	// the job hardly goes, is shown as not known.
	paceMaxLeft = 100 * time.Hour
)

// jobPace is what is measured of a job's pace.
type jobPace struct {
	// running is true while the job runs; at and done are the time of
	// the last measure and how much was done then.
	running bool
	at      time.Time
	done    int64
	// ran is how long the job has run, its waits and questions left out.
	ran time.Duration
	// rate is the speed, smoothed, per second: bytes, or items when the
	// job has no bytes to count; known says it has been measured once.
	rate  float64
	known bool
}

// jobDone is how much of a job is done, in what its pace is measured by.
func jobDone(j engine.Job) int64 {
	if j.Total > 0 {
		return j.Bytes
	}
	return int64(j.Items)
}

// measure takes a job's state into its pace, at an event of the job or a
// tick while it runs. The pace of a job that ended is let go.
func (m *Model) measure(j engine.Job) {
	if j.Ended() {
		delete(m.paces, j.ID)
		return
	}
	p := m.paces[j.ID]
	if p == nil {
		p = &jobPace{}
		m.paces[j.ID] = p
	}
	now := m.now()
	if j.State != engine.JobRunning {
		p.running = false
		return
	}
	done := jobDone(j)
	if !p.running {
		// It starts, or goes on after a wait: measured from now.
		p.running, p.at, p.done = true, now, done
		return
	}
	dt := now.Sub(p.at)
	if dt < paceGap {
		return
	}
	rate := float64(done-p.done) / dt.Seconds()
	if p.known {
		p.rate += (1 - math.Exp(-dt.Seconds()/paceSmooth.Seconds())) * (rate - p.rate)
	} else {
		p.rate, p.known = rate, true
	}
	p.ran += dt
	p.at, p.done = now, done
}

// measureAll measures the pace of the jobs running, at a tick: a job that
// has stopped going sends no event, and its speed falls only so.
func (m *Model) measureAll() {
	for id, p := range m.paces {
		if p.running {
			m.measure(m.jobs[id])
		}
	}
}

// paceDue is when the pace of the jobs running is next measured, or zero
// when no job runs.
func (m *Model) paceDue(now time.Time) time.Time {
	for _, p := range m.paces {
		if p.running {
			return now.Add(paceGap)
		}
	}
	return time.Time{}
}

// paceText is a running job's speed and the time it has left, as
// "15.1M/s · 0:11 left", or "" when it is not running. The time left is
// "-:--" until it can be guessed, and the speed "-" until measured.
func (m *Model) paceText(j engine.Job) string {
	p := m.paces[j.ID]
	if p == nil || !p.running || j.State != engine.JobRunning {
		return ""
	}
	rate := max(p.rate, 0)
	speed := "-/s" // not measured yet
	switch {
	case !p.known:
	case j.Total > 0:
		speed = human(int64(rate)) + "/s"
	default:
		speed = fmt.Sprintf("%d/s", int64(math.Round(rate)))
	}
	left := "-:--"
	if p.known && p.ran >= paceWarm && rate > 0 {
		var rest int64
		if j.Total > 0 {
			rest = j.Total - j.Bytes
		} else {
			rest = int64(j.ItemsTotal - j.Items)
		}
		if d := time.Duration(float64(max(rest, 0)) / rate * float64(time.Second)); d < paceMaxLeft {
			left = clockText(d)
		}
	}
	return speed + " · " + left + " left"
}

// clockText is a duration as m:ss, or h:mm:ss from an hour.
func clockText(d time.Duration) string {
	s := int64(d.Round(time.Second) / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
