package app

import (
	"hash/fnv"
	"math"
	"time"
)

const (
	swipeWindowDuration = 150 * time.Millisecond
	maxSwipeSamples     = 12
)

type swipeSample struct {
	t   time.Time
	pos float32
}

// SwipeDecision captures the physics-resolved outcome of a mouse or touch swipe gesture.
type SwipeDecision struct {
	Steps        int     // signed card delta (+1 next, -1 prev, ±2 strong flick, 0 snap back)
	Velocity     float32 // instantaneous end velocity in DIP/s
	Acceleration float32 // end acceleration in DIP/s²
	Impulse      float32 // normalized flick intensity in [-1, 1] for spring/tilt juice
}

// SwipeTracker records recent pointer/finger positions over time to compute
// velocity, acceleration, and momentum-projected flick decisions (modeled after
// iOS UIScrollView / Android VelocityTracker / HyperOS physics).
type SwipeTracker struct {
	startPos float32
	lastPos  float32
	started  bool
	samples  []swipeSample
}

// Reset begins a new gesture starting at pos using time.Now().
func (st *SwipeTracker) Reset(pos float32) {
	st.ResetAt(pos, time.Now())
}

// ResetAt begins a new gesture starting at pos at explicit timestamp now.
func (st *SwipeTracker) ResetAt(pos float32, now time.Time) {
	st.startPos = pos
	st.lastPos = pos
	st.started = true
	st.samples = st.samples[:0]
	st.samples = append(st.samples, swipeSample{t: now, pos: pos})
}

// Add records a new position sample using time.Now().
func (st *SwipeTracker) Add(pos float32) {
	st.AddAt(pos, time.Now())
}

// AddAt records a new position sample at explicit timestamp now.
func (st *SwipeTracker) AddAt(pos float32, now time.Time) {
	if !st.started {
		st.ResetAt(pos, now)
		return
	}
	st.lastPos = pos
	// Append or update identical timestamp sample so dt stays strictly positive.
	if n := len(st.samples); n > 0 && !now.After(st.samples[n-1].t) {
		st.samples[n-1].pos = pos
		return
	}
	st.samples = append(st.samples, swipeSample{t: now, pos: pos})
	cutoff := now.Add(-swipeWindowDuration)
	keep := 0
	for keep < len(st.samples)-2 && st.samples[keep].t.Before(cutoff) {
		keep++
	}
	if keep > 0 {
		copy(st.samples, st.samples[keep:])
		st.samples = st.samples[:len(st.samples)-keep]
	}
	if len(st.samples) > maxSwipeSamples {
		trim := len(st.samples) - maxSwipeSamples
		copy(st.samples, st.samples[trim:])
		st.samples = st.samples[:maxSwipeSamples]
	}
}

// Delta returns total displacement from gesture start in DIPs.
func (st *SwipeTracker) Delta() float32 {
	if !st.started {
		return 0
	}
	return st.lastPos - st.startPos
}

// Velocity returns smoothed tail velocity in DIP/s, stopping across any direction
// reversal so a pull-back immediately cancels an earlier flick.
// Returns 0 when fewer than 2 samples exist or dt is sub-millisecond (e.g. instant synthetic drags).
func (st *SwipeTracker) Velocity() float32 {
	n := len(st.samples)
	if n < 2 {
		return 0
	}
	last := st.samples[n-1]
	prev := st.samples[n-2]
	tailSign := float32(0)
	if d := last.pos - prev.pos; d > 0.5 {
		tailSign = 1
	} else if d < -0.5 {
		tailSign = -1
	}
	refIdx := n - 2
	target := last.t.Add(-70 * time.Millisecond)
	for i := n - 2; i >= 0; i-- {
		if i < n-2 && tailSign != 0 {
			seg := st.samples[i+1].pos - st.samples[i].pos
			if seg*tailSign < -0.5 {
				// Stop at the reversal point so end velocity reflects the latest gesture direction.
				break
			}
		}
		refIdx = i
		if !st.samples[i].t.After(target) {
			break
		}
	}
	ref := st.samples[refIdx]
	dt := last.t.Sub(ref.t).Seconds()
	if dt < 0.004 {
		return 0
	}
	return (last.pos - ref.pos) / float32(dt)
}

// Acceleration returns the end acceleration in DIP/s² by comparing the latest
// segment velocity against the preceding segment velocity.
func (st *SwipeTracker) Acceleration() float32 {
	n := len(st.samples)
	if n < 3 {
		return 0
	}
	// Use the last 3 samples (or split window in half when denser).
	mid := n - 2
	if n >= 5 {
		mid = n / 2
	}
	s0, s1, s2 := st.samples[0], st.samples[mid], st.samples[n-1]
	dt1 := s1.t.Sub(s0.t).Seconds()
	dt2 := s2.t.Sub(s1.t).Seconds()
	if dt1 < 0.004 || dt2 < 0.004 {
		return 0
	}
	v1 := (s1.pos - s0.pos) / float32(dt1)
	v2 := (s2.pos - s1.pos) / float32(dt2)
	dtMid := (dt1 + dt2) * 0.5
	if dtMid < 0.004 {
		return 0
	}
	return (v2 - v1) / float32(dtMid)
}

// Resolve evaluates displacement, instantaneous velocity, and acceleration to decide
// how many cards to advance (+1 for negative drag direction such as swipe-left/swipe-up,
// -1 for positive drag direction such as swipe-right/swipe-down).
func (st *SwipeTracker) Resolve(distanceThreshold, velocityThreshold, accelThreshold float32, maxSteps int) SwipeDecision {
	if maxSteps < 1 {
		maxSteps = 1
	}
	dx := st.Delta()
	v := st.Velocity()
	a := st.Acceleration()
	impulse := clampf32(v/1400, -1, 1)

	// Negative drag (swipe left / swipe up) advances forward (+1).
	signFor := func(val float32) int {
		if val < 0 {
			return 1
		}
		if val > 0 {
			return -1
		}
		return 0
	}

	// Strong momentum flick (velocity + optional acceleration boost).
	absV := float32(math.Abs(float64(v)))
	absA := float32(math.Abs(float64(a)))
	absDX := float32(math.Abs(float64(dx)))

	// Avoid flipping if the user pulled sharply back against their initial displacement.
	reversed := dx*v < -900

	if !reversed && absV >= velocityThreshold {
		steps := 1
		span := st.samples[len(st.samples)-1].t.Sub(st.samples[0].t)
		if maxSteps >= 2 && len(st.samples) >= 3 && span >= 25*time.Millisecond && absDX >= 150 &&
			(absV >= 1350 || (absV >= 1020 && absA >= accelThreshold*1.15 && v*a > 0)) {
			steps = 2
		}
		return SwipeDecision{
			Steps:        signFor(v) * steps,
			Velocity:     v,
			Acceleration: a,
			Impulse:      impulse,
		}
	}

	// Short crisp wrist flick detected by acceleration surge even before distance crosses threshold.
	if !reversed && absA >= accelThreshold && absV >= velocityThreshold*0.48 && v*a > 0 && absDX >= 12 {
		return SwipeDecision{
			Steps:        signFor(v),
			Velocity:     v,
			Acceleration: a,
			Impulse:      impulse,
		}
	}

	// Projected momentum coast (iOS-style ~140ms deceleration projection).
	projected := dx + v*0.14
	absProj := float32(math.Abs(float64(projected)))
	if !reversed && (absProj >= distanceThreshold || absDX >= distanceThreshold) {
		metric := projected
		if absDX > absProj {
			metric = dx
		}
		return SwipeDecision{
			Steps:        signFor(metric),
			Velocity:     v,
			Acceleration: a,
			Impulse:      impulse,
		}
	}

	return SwipeDecision{
		Steps:        0,
		Velocity:     v,
		Acceleration: a,
		Impulse:      impulse,
	}
}

// Clear resets the tracker to idle state.
func (st *SwipeTracker) Clear() {
	st.started = false
	st.startPos = 0
	st.lastPos = 0
	st.samples = st.samples[:0]
}

// cardDeskTilt returns a subtle, deterministic physical rotation angle (in degrees)
// for peeking back cards inside a desktop stack so they feel casually placed on a real desk.
func cardDeskTilt(itemID string, depth int) float32 {
	if depth <= 0 {
		return 0
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(itemID))
	// Normalized hash in [-1, 1]
	frac := (float32(h.Sum32()%1000) / 500.0) - 1.0
	if math.Abs(float64(frac)) < 0.25 {
		if frac < 0 {
			frac = -0.55
		} else {
			frac = 0.55
		}
	}
	// Alternate side subtly by layer depth for natural fanned balance.
	base := float32(3.4 + float64(depth-1)*1.8)
	sign := float32(1)
	if (depth%2 == 1 && frac < 0) || (depth%2 == 0 && frac >= 0) {
		sign = -1
	}
	return sign * (base + float32(math.Abs(float64(frac)))*1.5)
}

// cardDeskShiftX returns a tiny horizontal offset (DIPs) matching a card's desk tilt.
func cardDeskShiftX(itemID string, depth int) float32 {
	tilt := cardDeskTilt(itemID, depth)
	return clampf32(tilt*1.8, -13, 13)
}

// rubberBand applies smooth iOS-style elastic resistance beyond limit.
func rubberBand(offset, limit float32) float32 {
	if limit <= 0 {
		return offset * 0.35
	}
	sign := float32(1)
	if offset < 0 {
		sign = -1
		offset = -offset
	}
	const c float32 = 0.55
	return sign * ((1.0 - (1.0 / ((offset * c / limit) + 1.0))) * limit)
}

func clampf32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
