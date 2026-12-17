package iff

import "math"

// A rational interval measured in centiseconds. Round absolute change times
// so that neither CRNG fractions nor CCRT microseconds accumulate drift.
type cyclePeriod struct{ num, den int64 }

func (p cyclePeriod) reduced() cyclePeriod {
	d := gcd(p.num, p.den)
	return cyclePeriod{p.num / d, p.den / d}
}

func (p cyclePeriod) changeTime(step int64) int64 {
	return (step*p.num + p.den/2) / p.den
}

// Include changes whose rounded time is at or before the frame start.
func (p cyclePeriod) stepAt(t int64) int64 {
	if t == 0 {
		return 0
	}
	return ((2*t+1)*p.den - 1) / (2 * p.num)
}

const maxCycleFrames = 120
const maxCycleTime = maxCycleFrames * math.MaxUint16

func cycleFrameDelays(ranges []colorRange) []int {
	end := max(int64(2), cycleLoopEnd(ranges))
	var delays []int
	for t := int64(0); len(delays) < maxCycleFrames && t < end; {
		next := end
		for _, r := range ranges {
			next = min(next, r.period.changeTime(r.period.stepAt(t)+1))
		}
		// Combine changes less than two centiseconds apart. Long holds may
		// span multiple frames because the GIF delay field is a 16-bit word.
		next = max(next, t+2)
		if end-next == 1 {
			next = end
		}
		if next-t > math.MaxUint16 {
			next = min(t+math.MaxUint16, next-2)
		}
		delays = append(delays, int(next-t))
		t = next
	}
	return delays
}

func (r colorRange) loopPeriod() cyclePeriod {
	p := r.period
	p.num *= int64(r.High) - int64(r.Low) + 1
	return p.reduced()
}

// For reduced rational loop lengths, the smallest shared loop is the LCM
// of the numerators divided by the GCD of the denominators. Bound the LCM
// before multiplying: longer loops already exceed the playable preview.
func cycleLoopEnd(ranges []colorRange) int64 {
	var den int64
	for _, r := range ranges {
		den = gcd(den, r.loopPeriod().den)
	}
	num := int64(1)
	for _, r := range ranges {
		n := r.loopPeriod().num
		factor := n / gcd(num, n)
		if num > maxCycleTime*den/factor {
			return maxCycleTime
		}
		num *= factor
	}
	return (num + den/2) / den
}

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
