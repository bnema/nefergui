package ui

import (
	"math"
	"time"
)

// Scroll motion tunables.
const (
	// scrollSpringOmega is the natural frequency (rad/s) of the critically
	// damped spring used for animated scrolls; 50 settles a 400px jump to
	// within 0.5px in about 185ms.
	scrollSpringOmega = 50.0
	// scrollSettleDist is the distance (px) under which an animation snaps to its target.
	scrollSettleDist = 0.5
	// scrollSettleVel is the speed (px/s) under which an animation may snap to its target.
	scrollSettleVel = 20.0
	// scrollFlingTau is the time constant (s) of the exponential fling decay.
	scrollFlingTau = 0.325
	// scrollFlingMinVel is the release speed (px/s) needed to start a fling.
	scrollFlingMinVel = 100.0
	// scrollFlingMaxVel caps the release speed (px/s).
	scrollFlingMaxVel = 8000.0
	// scrollFlingStopVel is the speed (px/s) under which a fling stops.
	scrollFlingStopVel = 20.0
	// scrollVelWindow is how far back (s) release velocity samples are used.
	scrollVelWindow = 0.100
	// scrollVelRestTimeout is the idle time (s) after the last finger sample
	// past which a release produces no fling (the finger rested).
	scrollVelRestTimeout = 0.070
	// scrollVelSamples is the velocity tracker ring size.
	scrollVelSamples = 16
	// scrollWheelMinStep is the minimum pixels per wheel notch.
	scrollWheelMinStep = 40.0
)

type scrollMode uint8

const (
	scrollIdle scrollMode = iota
	scrollAnimate
	scrollDirect
	scrollFling
)

type velSample struct {
	t time.Time
	d float64
}

// scrollMotion is the motion state of one scroll axis. The zero value is
// idle at position 0. It never allocates.
type scrollMotion struct {
	pos          float64
	vel          float64
	target       float64
	flingMapped  bool           // settle at an explicit mapped target
	flingMapping virtualMapping // layout-to-virtual velocity conversion
	mode         scrollMode
	last         time.Time

	// aiming follows row aimRow of a list with blocks, see followScrollAims.
	aiming          bool
	aimRow, retries int

	ring  [scrollVelSamples]velSample
	head  int // next write index
	count int
}

// Pos returns the current position.
func (m *scrollMotion) Pos() float64 { return m.pos }

// Active reports whether motion is in progress and more frames are needed.
func (m *scrollMotion) Active() bool { return m.mode == scrollAnimate || m.mode == scrollFling }

// SetPos jumps to p and stops all motion.
func (m *scrollMotion) SetPos(p float64) {
	m.pos, m.target = p, p
	m.Cancel()
}

// Cancel stops all motion at the current position.
func (m *scrollMotion) Cancel() {
	m.vel = 0
	m.target = m.pos
	m.mode = scrollIdle
	m.count = 0
	m.aiming = false
}

// rescaleFling preserves surface speed without moving the content offset.
func (m *scrollMotion) rescaleFling(factor float64) {
	if m.mode == scrollFling {
		m.vel *= factor
		if m.flingMapped {
			m.target = m.pos + m.vel*scrollFlingTau
		}
	}
}

// Target returns where the current motion will come to rest. It is not
// clamped; Step clamps against the live range.
func (m *scrollMotion) Target() float64 {
	switch m.mode {
	case scrollAnimate:
		return m.target
	case scrollFling:
		if m.flingMapped {
			return m.target
		}
		return m.pos + m.vel*scrollFlingTau
	}
	return m.pos
}

// ScrollBy animates toward Target()+delta, keeping the current velocity.
// A delta against the current direction starts from the current position.
func (m *scrollMotion) ScrollBy(delta float64, now time.Time) {
	m.aiming = false
	m.advance(now, math.Inf(-1), math.Inf(1))
	base := m.Target()
	if (base-m.pos)*delta < 0 {
		base = m.pos // a reversal restarts from the current position
	}
	m.target = base + delta
	if m.mode != scrollAnimate && m.mode != scrollFling {
		m.vel = 0
	}
	m.mode = scrollAnimate
	m.later(now)
}

// ScrollTo animates toward p, keeping the current velocity.
func (m *scrollMotion) ScrollTo(p float64, now time.Time) {
	m.aiming = false
	m.advance(now, math.Inf(-1), math.Inf(1))
	if m.mode != scrollAnimate && m.mode != scrollFling {
		m.vel = 0
	}
	m.target = p
	m.mode = scrollAnimate
	m.later(now)
}

// later moves the clock to now unless now lags the last step (an event time
// older than the frame clock), which would replay that interval.
func (m *scrollMotion) later(now time.Time) {
	if now.After(m.last) {
		m.last = now
	}
}

// MoveBy moves the position 1:1 (finger on touchpad) and records the delta
// for release velocity. Any animation or fling stops.
func (m *scrollMotion) MoveBy(delta float64, now time.Time) {
	if m.mode != scrollDirect {
		m.mode = scrollDirect
		m.count = 0
	}
	m.aiming = false
	m.vel = 0
	m.pos += delta
	m.target = m.pos
	m.last = now
	m.ring[m.head] = velSample{t: now, d: delta}
	m.head = (m.head + 1) % scrollVelSamples
	if m.count < scrollVelSamples {
		m.count++
	}
}

// Release ends direct motion and starts a fling if the finger was moving.
func (m *scrollMotion) Release(now time.Time) {
	m.release(now, virtualMapping{})
}

func (m *scrollMotion) release(now time.Time, mapping virtualMapping) {
	if m.mode != scrollDirect {
		return
	}
	v := m.releaseVelocity(now)
	m.count = 0
	m.last = now
	virtualVel := v * mapping.slope(m.pos, v)
	if math.Abs(virtualVel) < scrollFlingMinVel {
		m.mode, m.vel = scrollIdle, 0
		return
	}
	virtualVel = math.Max(-scrollFlingMaxVel, math.Min(scrollFlingMaxVel, virtualVel))
	m.vel = virtualVel
	m.flingMapping = mapping
	m.flingMapped = mapping.capped()
	if m.flingMapped {
		// The slope can change along the fling; map its destination, not
		// just the release velocity, to preserve travel across the join.
		m.target = mapping.addOffset(m.pos, virtualVel*scrollFlingTau)
		m.vel = (m.target - m.pos) / scrollFlingTau
	}
	m.mode = scrollFling
}

// releaseVelocity estimates px/s from samples within scrollVelWindow of the
// newest one. The oldest sample in the window only marks the start time.
func (m *scrollMotion) releaseVelocity(now time.Time) float64 {
	if m.count < 2 {
		return 0
	}
	newest := m.ring[(m.head-1+scrollVelSamples)%scrollVelSamples]
	if now.Sub(newest.t).Seconds() > scrollVelRestTimeout {
		return 0
	}
	var sum float64
	start := newest.t
	for i := 1; i < m.count; i++ {
		s := m.ring[(m.head-1-i+2*scrollVelSamples)%scrollVelSamples]
		if newest.t.Sub(s.t).Seconds() > scrollVelWindow {
			break
		}
		// Include the delta of the newer neighbour; s marks the start.
		sum += m.ring[(m.head-i+2*scrollVelSamples)%scrollVelSamples].d
		start = s.t
	}
	span := newest.t.Sub(start).Seconds()
	if span <= 0 {
		return 0
	}
	return sum / span
}

// Step advances the motion to now within [0, max] and returns the position
// and whether more frames are needed. Hitting an edge stops the motion.
func (m *scrollMotion) Step(now time.Time, max float64) (pos float64, active bool) {
	if max < 0 {
		max = 0
	}
	if m.mode == scrollAnimate {
		m.target = math.Max(0, math.Min(max, m.target))
	}
	m.advance(now, 0, max)
	m.later(now)
	return m.pos, m.Active()
}

func (m *scrollMotion) advance(now time.Time, lo, hi float64) {
	dt := 0.0
	if !m.last.IsZero() {
		dt = now.Sub(m.last).Seconds()
	}
	if dt < 0 {
		dt = 0
	}
	switch m.mode {
	case scrollAnimate:
		// Exact critically damped spring: x = T + (c1 + c2 t) e^{-wt}.
		w := scrollSpringOmega
		c1 := m.pos - m.target
		c2 := m.vel + w*c1
		e := math.Exp(-w * dt)
		m.pos = m.target + (c1+c2*dt)*e
		m.vel = (c2 - w*(c1+c2*dt)) * e
		if math.Abs(m.pos-m.target) < scrollSettleDist && math.Abs(m.vel) < scrollSettleVel {
			m.pos, m.vel, m.mode = m.target, 0, scrollIdle
		}
	case scrollFling:
		e := math.Exp(-dt / scrollFlingTau)
		m.pos += m.vel * scrollFlingTau * (1 - e)
		m.vel *= e
		if math.Abs(m.vel)*m.flingMapping.slope(m.pos, m.vel) < scrollFlingStopVel {
			if m.flingMapped {
				m.pos = m.target
			}
			m.vel, m.mode = 0, scrollIdle
		}
	}
	if m.pos < lo || m.pos > hi {
		m.pos = math.Max(lo, math.Min(hi, m.pos))
		if m.mode != scrollDirect {
			m.vel, m.mode = 0, scrollIdle
		}
		m.target = m.pos
	}
	if m.mode == scrollIdle {
		m.target = m.pos
	}
}

// wheelStep returns the pixels scrolled per wheel notch for a viewport of
// the given size: viewport^(2/3) like GTK4, at least scrollWheelMinStep.
func wheelStep(viewport float64) float64 {
	return math.Max(scrollWheelMinStep, math.Pow(math.Max(viewport, 0), 2.0/3.0))
}
