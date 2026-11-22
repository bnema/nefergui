package ui

import (
	"math"
	"testing"
	"time"
)

var motionT0 = time.Unix(1000, 0)

func ms(n float64) time.Time { return motionT0.Add(time.Duration(n * float64(time.Millisecond))) }

func runMotion(m *scrollMotion, from, to, step float64, max float64) float64 {
	var p float64
	for t := from + step; t <= to+1e-9; t += step {
		p, _ = m.Step(ms(t), max)
	}
	return p
}

func TestScrollMotionFrameRateIndependent(t *testing.T) {
	for _, kind := range []string{"animate", "fling"} {
		var got []float64
		for _, step := range []float64{32, 16, 4} {
			var m scrollMotion
			m.SetPos(500)
			m.Step(ms(0), 5000)
			if kind == "animate" {
				m.ScrollBy(300, ms(0))
			} else {
				for i := 0; i <= 5; i++ {
					m.MoveBy(10, ms(float64(i*8)))
				}
				m.Release(ms(40))
				m.Step(ms(40), 5000)
			}
			got = append(got, runMotion(&m, 40, 40+64, step, 5000))
		}
		for _, g := range got[1:] {
			if math.Abs(g-got[0]) > 0.5 {
				t.Fatalf("%s: positions differ by step: %v", kind, got)
			}
		}
	}
}

func TestScrollMotionSettles(t *testing.T) {
	var m scrollMotion
	m.Step(ms(0), 1000)
	m.ScrollBy(400, ms(0))
	p := runMotion(&m, 0, 200, 4, 1000)
	if p != 400 || m.Active() {
		t.Fatalf("not settled at 200ms: pos=%v active=%v", p, m.Active())
	}
	m2 := scrollMotion{}
	m2.Step(ms(0), 1000)
	m2.ScrollBy(400, ms(0))
	if p := runMotion(&m2, 0, 100, 4, 1000); p >= 400 || !m2.Active() {
		t.Fatalf("settled too fast: %v", p)
	}
}

func TestScrollMotionRetargetContinuity(t *testing.T) {
	var m scrollMotion
	m.Step(ms(0), 5000)
	m.ScrollBy(300, ms(0))
	m.Step(ms(40), 5000)
	pos, vel := m.pos, m.vel
	m.ScrollBy(300, ms(40))
	if m.pos != pos || m.vel != vel {
		t.Fatalf("retarget jumped: pos %v->%v vel %v->%v", pos, m.pos, vel, m.vel)
	}
	if m.Target() != 600 {
		t.Fatalf("accumulated target = %v, want 600", m.Target())
	}
	// Velocity stays continuous right after the retarget.
	m.Step(ms(41), 5000)
	if math.Abs(m.vel-vel) > math.Abs(vel)*0.2 {
		t.Fatalf("velocity jumped after retarget: %v -> %v", vel, m.vel)
	}
	if p := runMotion(&m, 41, 400, 8, 5000); p != 600 {
		t.Fatalf("final = %v, want 600", p)
	}
}

func TestScrollMotionFlingDistance(t *testing.T) {
	var m scrollMotion
	m.Step(ms(0), 1e6)
	// 20px every 10ms = 2000 px/s.
	for i := 0; i <= 8; i++ {
		m.MoveBy(20, ms(float64(i*10)))
	}
	start := m.pos
	m.Release(ms(85))
	if math.Abs(m.vel-2000) > 1 {
		t.Fatalf("release velocity = %v, want 2000", m.vel)
	}
	want := start + 2000*scrollFlingTau
	if math.Abs(m.Target()-want) > 1e-6 {
		t.Fatalf("Target = %v, want %v", m.Target(), want)
	}
	m.last = ms(85)
	p := runMotion(&m, 85, 5000, 16, 1e6)
	if m.Active() || math.Abs(p-want) > 20*scrollFlingTau+1 {
		t.Fatalf("fling end = %v, want ~%v", p, want)
	}
}

func TestScrollMotionReleaseAfterRest(t *testing.T) {
	var m scrollMotion
	for i := 0; i <= 8; i++ {
		m.MoveBy(20, ms(float64(i*10)))
	}
	m.Release(ms(80 + 100))
	if m.Active() || m.vel != 0 {
		t.Fatalf("fling after rest: vel=%v", m.vel)
	}
}

func TestScrollMotionFlingCapAndThreshold(t *testing.T) {
	var m scrollMotion
	for i := 0; i <= 4; i++ {
		m.MoveBy(500, ms(float64(i*5)))
	}
	m.Release(ms(20))
	if m.vel != scrollFlingMaxVel {
		t.Fatalf("vel = %v, want cap", m.vel)
	}
	var s scrollMotion
	for i := 0; i <= 4; i++ {
		s.MoveBy(0.5, ms(float64(i*10)))
	}
	s.Release(ms(40))
	if s.Active() {
		t.Fatalf("slow release started fling")
	}
}

func TestScrollMotionClamp(t *testing.T) {
	var m scrollMotion
	m.Step(ms(0), 1000)
	m.ScrollBy(5000, ms(0))
	if p, _ := m.Step(ms(1), 1000); p > 1000 {
		t.Fatalf("pos beyond max: %v", p)
	}
	if p := runMotion(&m, 1, 400, 16, 1000); p != 1000 || m.Active() {
		t.Fatalf("clamped end = %v active=%v", p, m.Active())
	}
	// Shrinking content clamps and stops.
	m.ScrollBy(-200, ms(400))
	if p, active := m.Step(ms(416), 300); p != 300 || active {
		t.Fatalf("shrink: pos=%v active=%v", p, active)
	}
	// Fling into the top edge stops at 0.
	var f scrollMotion
	f.SetPos(50)
	for i := 0; i <= 5; i++ {
		f.MoveBy(-20, ms(float64(i*10)))
	}
	f.Release(ms(50))
	if p := runMotion(&f, 50, 300, 16, 1000); p != 0 || f.Active() || f.vel != 0 {
		t.Fatalf("fling edge: pos=%v active=%v", p, f.Active())
	}
	// Negative-target scroll from 0 is a no-op at the edge.
	var z scrollMotion
	z.ScrollBy(-100, ms(0))
	if p, active := z.Step(ms(16), 1000); p != 0 || active {
		t.Fatalf("top: pos=%v active=%v", p, active)
	}
}

func TestScrollMotionTargetAndCancel(t *testing.T) {
	var m scrollMotion
	m.Step(ms(0), 1000)
	m.ScrollBy(100, ms(0))
	m.ScrollBy(100, ms(10))
	if m.Target() != 200 {
		t.Fatalf("Target = %v", m.Target())
	}
	m.Step(ms(30), 1000)
	p := m.pos
	m.Cancel()
	if m.Active() || m.Target() != p {
		t.Fatalf("cancel: active=%v target=%v pos=%v", m.Active(), m.Target(), p)
	}
	if q, _ := m.Step(ms(100), 1000); q != p {
		t.Fatalf("moved after cancel: %v", q)
	}
}

func TestScrollMotionNoAllocs(t *testing.T) {
	var m scrollMotion
	n := 0.0
	a := testing.AllocsPerRun(100, func() {
		n++
		m.MoveBy(3, ms(n))
		m.Step(ms(n), 1e6)
		m.ScrollBy(10, ms(n))
		m.Step(ms(n+1), 1e6)
		m.Release(ms(n + 1))
	})
	if a != 0 {
		t.Fatalf("allocs = %v", a)
	}
}

func TestScrollWheelStep(t *testing.T) {
	if s := wheelStep(10); s != scrollWheelMinStep {
		t.Fatalf("small viewport step = %v", s)
	}
	if s := wheelStep(1000); math.Abs(s-100) > 1e-9 {
		t.Fatalf("wheelStep(1000) = %v, want 100", s)
	}
}
