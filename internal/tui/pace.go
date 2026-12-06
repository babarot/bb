package tui

import (
	"fmt"
	"math"
	"time"

	"github.com/babarot/tfx/internal/engine"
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
	// paceMaxLeft is the longest time left written out; a longer guess
	// says little, and is written as more than it.
	paceMaxLeft = 10 * time.Hour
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

// The widths of the parts of a job's pace: they are kept whatever their
// values, so that the bar beside them keeps its length as the speed
// changes and as the guesses come.
const (
	paceSpeedWidth = 7 // "94.8M/s"
	paceLeftWidth  = 5 // "59:59", "9h59m"
)

// paceText is a running job's speed and the time it has left, as
// " 111M/s ·  0:24 left", or "" when it is not running. Its width is the
// same whatever it says: the speed is "-/s" until measured, and the time
// left "-:--" until it can be guessed.
func (m *Model) paceText(j engine.Job) string {
	if j.State != engine.JobRunning {
		return ""
	}
	speed, left := "-/s", "-:--"
	if p := m.paces[j.ID]; p != nil && p.running && p.known {
		rate := max(p.rate, 0)
		if j.Total > 0 {
			speed = sizeText(rate) + "/s"
		} else {
			speed = countText(rate) + "/s"
		}
		if p.ran >= paceWarm && rate > 0 {
			var rest int64
			if j.Total > 0 {
				rest = j.Total - j.Bytes
			} else {
				rest = int64(j.ItemsTotal - j.Items)
			}
			left = leftText(float64(max(rest, 0)) / rate)
		}
	}
	return rjust(speed, paceSpeedWidth) + " · " + rjust(left, paceLeftWidth) + " left"
}

// leftText is a time left in seconds in at most five cells: m:ss under an
// hour, then 1h02m, and >10h past paceMaxLeft.
func leftText(secs float64) string {
	if secs >= paceMaxLeft.Seconds() {
		return ">10h"
	}
	s := int64(math.Round(secs))
	if s >= 3600 {
		return fmt.Sprintf("%dh%02dm", s/3600, s%3600/60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// sizeText is a number of bytes in at most five cells, with three
// significant digits: 512B, 9.99M, 94.8M, 111M. The units are of 1024, as
// in human, but the next is taken from 1000, so that the number keeps to
// three digits.
func sizeText(n float64) string {
	return threeDigits(n, 1024, []string{"B", "K", "M", "G", "T"})
}

// countText is a count in at most five cells, as sizeText: 12, 1.20K.
func countText(n float64) string {
	return threeDigits(n, 1000, []string{"", "K", "M", "G"})
}

func threeDigits(n, base float64, units []string) string {
	u := 0
	for n >= 999.5 && u < len(units)-1 {
		n /= base
		u++
	}
	switch {
	case u == 0:
		return fmt.Sprintf("%d%s", int64(math.Round(n)), units[0])
	case n < 9.995:
		return fmt.Sprintf("%.2f%s", n, units[u])
	case n < 99.95:
		return fmt.Sprintf("%.1f%s", n, units[u])
	}
	return fmt.Sprintf("%.0f%s", n, units[u])
}
