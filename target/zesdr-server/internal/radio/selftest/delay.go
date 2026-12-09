//
// delay.go: a pulse's delay and the path's figures from a window (ARCH-142)
//
// Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
//    developed at Bitqan Systems Design (bitqan.ae)
//         From Idea to Manufacturable Product
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
//

// From the sent pulse tx and one receive channel's window rx, received
// from the same sample counter, in a sample's units (one reply's window,
// or the coherent sum of many divided by their count):
//   - the delay in sets: the complex cross-correlation's peak (the window
//     without its mean, ARCH-142; both zero-padded to a power of two,
//     FFT(rx) times conj(FFT(tx)), its inverse), then the fraction to
//     delayTolerance of a set by a golden-section search of its
//     band-limited form,
//     (1/N) |sum_k X[k] e^(j 2 pi k tau / N)|, within a set of the peak;
//   - a least-squares fit, in float64, of the window as received to the
//     pulse shifted by that delay in the frequency domain, s:
//     rx = a s + b conj(s) + e (+ f o with two channels, o the other
//     channel's pulse shifted alike, f its stray into this one);
//   - from them the path's gain and phase (a), the SNR (the fit's signal
//     against its residual), the image rejection |a| / |b|, the gain and
//     phase imbalance (mu x + nu conj(x), mu = (1 + g e^-jphi) / 2,
//     nu = (1 - g e^jphi) / 2), the DC (e) and the stray (|f| / |a|).
// A window whose correlation's peak power is not delayDetect times its
// mean over the window's lags holds no pulse, and is refused with
// errNoPeak, as is a fit without a solution with errSingular. The gain and
// phase imbalance are referred to the transmitter: b / a is nu / mu of an
// imbalance before the path, and of one after it nu / mu turned by twice
// the path's phase (ARCH-142).

package selftest

import (
	"errors"
	"fmt"
	"math"
	"math/cmplx"
)

const (
	// delayGolden is the golden section, (sqrt(5) - 1) / 2.
	delayGolden = 0.6180339887498949
	// delayTolerance is the search's last interval, in sets.
	delayTolerance = 1e-4
	// delayReach is the search's interval on either side of the peak's
	// lag, in sets.
	delayReach = 1.0
	// delayTermsMax is the fit's most terms: s, conj(s), 1 and o.
	delayTermsMax = 4
	// delayTermsOwn is the fit's terms without the other pulse.
	delayTermsOwn = 3
	// delayDetect is the least ratio of the correlation's peak power to
	// its mean power over the window's lags that holds the pulse.
	delayDetect = 16
	// delayTiny is the least magnitude of a pivot, a ratio and a power.
	delayTiny = 1e-15
	// delayAmplitudeDB and delayPowerDB are dB per decade of a magnitude
	// and of a power.
	delayAmplitudeDB, delayPowerDB = 20, 10
	// delayHalfTurnDeg is half a turn, in degrees.
	delayHalfTurnDeg = 180
)

var (
	// errNoPeak refuses a window whose correlation with the pulse has no
	// peak of delayDetect times its mean power.
	errNoPeak = errors.New("the window holds no correlation peak")
	// errSingular refuses a fit whose equations have no single solution.
	errSingular = errors.New("the fit has no solution")
)

// delayFit is one channel's figures from a window.
type delayFit struct {
	// sets is the delay, in sets.
	sets float64
	// peak is the band-limited correlation's magnitude at the delay.
	peak float64
	// gainDB and phaseDeg are a's magnitude and angle.
	gainDB, phaseDeg float64
	// snrDB is the fit's signal against its residual.
	snrDB float64
	// imageDB is |a| / |b|.
	imageDB float64
	// gainImbalanceDB and phaseImbalanceDeg are g and phi.
	gainImbalanceDB, phaseImbalanceDeg float64
	// dcDBFS is e against full scale.
	dcDBFS float64
	// strayDB is |f| / |a|, with the other channel's pulse; 0 without.
	strayDB float64
}

// delay is the estimate of pulses of txSets sets in windows of rxSets: an
// FFT's plan and its buffers, made once. One goroutine uses it at a time.
type delay struct {
	// plan is the FFT of the zero-padded pulse and window.
	plan *fft
	// txSets and rxSets are the pulse's and the window's sets.
	txSets, rxSets int
	// t, r and x are FFT(tx), FFT(rx) and their product.
	t, r, x []complex64
	// c is the correlation, then the shifted pulse; o the other pulse,
	// shifted.
	c, o []complex64
}

// newDelay makes the estimate of pulses of txSets sets in windows of
// rxSets, its FFT the power of two at or above their sum. Returns it, or
// an error for no sets or an FFT beyond fftSizeMax.
func newDelay(txSets, rxSets int) (*delay, error) {
	// The sets, and the FFT's size.
	if txSets < 1 || rxSets < 1 {
		return nil, fmt.Errorf("a pulse of %d sets in a window of %d: 1 or more each", txSets, rxSets)
	}
	n := fftSizeMin
	for n < txSets+rxSets && n <= fftSizeMax {
		n *= 2
	}
	plan, err := newFFT(n)
	if err != nil {
		return nil, err
	}

	// The buffers.
	return &delay{plan: plan, txSets: txSets, rxSets: rxSets, t: make([]complex64, n),
		r: make([]complex64, n), x: make([]complex64, n), c: make([]complex64, n),
		o: make([]complex64, n)}, nil
}

// Measure returns one channel's figures from its pulse tx (txSets sets),
// the other channel's pulse other (txSets sets, or nil with one channel)
// and the window rx (rxSets sets). Returns errNoPeak or errSingular when
// it refuses the window, or an error for another number of sets.
func (d *delay) Measure(tx, other, rx []complex64) (delayFit, error) {
	// The lengths.
	if len(tx) != d.txSets || len(rx) != d.rxSets || (other != nil && len(other) != d.txSets) {
		return delayFit{}, fmt.Errorf("a pulse of %d sets, another of %d and a window of %d: %d, %d and %d",
			len(tx), len(other), len(rx), d.txSets, d.txSets, d.rxSets)
	}

	// The correlation's peak, refined.
	d.correlate(tx, rx)
	lag := d.peakLag()
	if !d.detected(lag) {
		return delayFit{}, errNoPeak
	}
	fit := delayFit{sets: d.fraction(lag)}
	fit.peak = d.band(fit.sets)

	// The fit at that delay.
	if err := d.fitWindow(other, rx, &fit); err != nil {
		return delayFit{}, err
	}
	return fit, nil
}

// correlate sets x to FFT(rx) times conj(FFT(tx)), rx without its mean
// (ARCH-142), both zero-padded, and c to its inverse.
func (d *delay) correlate(tx, rx []complex64) {
	// The window without its mean, both zero-padded and transformed.
	clear(d.t[copy(d.t, tx):])
	clear(d.r[copy(d.r, rx):])
	dc := complex64(average(rx))
	for n := range rx {
		d.r[n] -= dc
	}
	d.plan.Forward(d.t, d.t)
	d.plan.Forward(d.r, d.r)

	// Their product, and its inverse.
	for k, t := range d.t {
		d.x[k] = d.r[k] * complex(real(t), -imag(t))
	}
	d.plan.Inverse(d.c, d.x)
}

// Correlation returns the magnitude of the correlation of the window rx
// (rxSets sets) with the pulse tx (txSets sets) at each of the window's
// lags, as Measure correlates them, its largest 1; all 0 for a
// correlation of zeros.
func (d *delay) Correlation(tx, rx []complex64) []float32 {
	d.correlate(tx, rx)
	out := make([]float32, d.rxSets)
	var most float64
	for k := range out {
		most = max(most, cmplx.Abs(complex128(d.c[k])))
	}
	if most == 0 {
		return out
	}
	for k := range out {
		out[k] = float32(cmplx.Abs(complex128(d.c[k])) / most)
	}
	return out
}

// average returns the mean of z, summed in complex128.
func average(z []complex64) complex128 {
	var sum complex128
	for _, v := range z {
		sum += complex128(v)
	}
	return sum / complex(float64(len(z)), 0)
}

// peakLag returns the window's lag with the largest |c|, the first of
// equals.
func (d *delay) peakLag() int {
	// The largest |c|^2 over the window's lags.
	best, most := 0, norm(complex128(d.c[0]))
	for k := 1; k < d.rxSets; k++ {
		if p := norm(complex128(d.c[k])); p > most {
			best, most = k, p
		}
	}
	return best
}

// detected says whether the correlation's power at lag passes
// delayDetect times its mean over the window's lags (ARCH-142).
func (d *delay) detected(lag int) bool {
	var sum float64
	for _, c := range d.c[:d.rxSets] {
		sum += norm(complex128(c))
	}
	return norm(complex128(d.c[lag])) > delayDetect*sum/float64(d.rxSets)
}

// norm returns |z|^2.
func norm(z complex128) float64 {
	return real(z)*real(z) + imag(z)*imag(z)
}

// band returns the band-limited correlation's magnitude at tau sets:
// (1/N) |sum_k X[k] e^(j 2 pi k tau / N)| over the signed frequencies, the
// positive from 0 below N / 2, the negative from -1 to -N / 2, each half's
// phase by a recurrence in float64.
func (d *delay) band(tau float64) float64 {
	n := len(d.x)
	w := cmplx.Exp(complex(0, fftTurn*tau/float64(n)))
	back := cmplx.Conj(w)
	var sum complex128

	// The positive frequencies.
	up := complex(1, 0)
	for k := range n / 2 {
		sum += complex128(d.x[k]) * up
		up *= w
	}

	// The negative frequencies.
	down := back
	for k := 1; k <= n/2; k++ {
		sum += complex128(d.x[n-k]) * down
		down *= back
	}
	return cmplx.Abs(sum) / float64(n)
}

// fraction returns the maximum of band within delayReach of lag, by a
// golden-section search to delayTolerance.
func (d *delay) fraction(lag int) float64 {
	// The interval and its two inner points.
	lo, hi := float64(lag)-delayReach, float64(lag)+delayReach
	p, q := hi-delayGolden*(hi-lo), lo+delayGolden*(hi-lo)
	fp, fq := d.band(p), d.band(q)

	// The interval narrowed to the side of the larger point, one new
	// point each step.
	for hi-lo > delayTolerance {
		if fp > fq {
			hi, q, fq = q, p, fp
			p = hi - delayGolden*(hi-lo)
			fp = d.band(p)
		} else {
			lo, p, fp = p, q, fq
			q = lo + delayGolden*(hi-lo)
			fq = d.band(q)
		}
	}
	return (lo + hi) / 2
}

// shift sets out to the pulse of the transform spectrum delayed by tau
// sets: spectrum times e^(-j 2 pi f tau / N), f the signed frequency, and
// its inverse. out may be spectrum itself.
func (d *delay) shift(spectrum []complex64, tau float64, out []complex64) {
	n := len(spectrum)
	for k, s := range spectrum {
		// The signed frequency's phase, in float64.
		f := float64(k)
		if k >= n/2 {
			f -= float64(n)
		}
		out[k] = s * complex64(cmplx.Exp(complex(0, -fftTurn*f*tau/float64(n))))
	}
	d.plan.Inverse(out, out)
}

// shiftOther sets o to the other pulse delayed by tau sets.
func (d *delay) shiftOther(other []complex64, tau float64) {
	// The pulse zero-padded, transformed and delayed.
	clear(d.o[copy(d.o, other):])
	d.plan.Forward(d.o, d.o)
	d.shift(d.o, tau, d.o)
}

// terms writes the fit's terms at set n into phi: s, conj(s), 1, and the
// other pulse o[n] when o is given. Returns their number.
func terms(s complex128, o []complex64, n int, phi *[delayTermsMax]complex128) int {
	// The own terms, then the other pulse's.
	phi[0], phi[1], phi[2] = s, cmplx.Conj(s), 1
	if o == nil {
		return delayTermsOwn
	}
	phi[delayTermsOwn] = complex128(o[n])
	return delayTermsMax
}

// solve solves g v = h for v by Gaussian elimination with partial
// pivoting, over the first m rows and columns; g and h are changed.
// Returns errSingular for a pivot below delayTiny.
func solve(g *[delayTermsMax][delayTermsMax]complex128, h *[delayTermsMax]complex128, m int,
	v *[delayTermsMax]complex128) error {
	for i := range m {
		// The row with the largest pivot swapped up.
		best := i
		for k := i + 1; k < m; k++ {
			if cmplx.Abs(g[k][i]) > cmplx.Abs(g[best][i]) {
				best = k
			}
		}
		if cmplx.Abs(g[best][i]) < delayTiny {
			return errSingular
		}
		g[i], g[best] = g[best], g[i]
		h[i], h[best] = h[best], h[i]

		// The column below the pivot eliminated.
		for k := i + 1; k < m; k++ {
			f := g[k][i] / g[i][i]
			for j := i; j < m; j++ {
				g[k][j] -= f * g[i][j]
			}
			h[k] -= f * h[i]
		}
	}

	// Back substitution.
	for i := m - 1; i >= 0; i-- {
		sum := h[i]
		for j := i + 1; j < m; j++ {
			sum -= g[i][j] * v[j]
		}
		v[i] = sum / g[i][i]
	}
	return nil
}

// db returns ratio in dB, a magnitude's, ratio at least delayTiny.
func db(ratio float64) float64 {
	return delayAmplitudeDB * math.Log10(math.Max(ratio, delayTiny))
}

// degrees returns radians in degrees.
func degrees(radians float64) float64 {
	return radians * delayHalfTurnDeg / math.Pi
}

// imbalance returns the gain and phase imbalance, in dB and degrees, from
// r = nu / mu: mu = (1 - conj(r)) / (1 - |r|^2), as mu + conj(nu) = 1,
// and g e^-jphi = 2 mu - 1.
func imbalance(r complex128) (gainDB, phaseDeg float64) {
	// mu from r, then g and phi from 2 mu - 1.
	num, den := 1-cmplx.Conj(r), 1-norm(r)
	mu := complex(real(num)/den, imag(num)/den)
	ge := 2*mu - 1
	return db(cmplx.Abs(ge)), -degrees(cmplx.Phase(ge))
}

// fitWindow fits rx to the pulse delayed by fit.sets, the other pulse
// too when given, and sets fit's figures. Returns errSingular when the fit
// has no solution.
func (d *delay) fitWindow(other, rx []complex64, fit *delayFit) error {
	var g [delayTermsMax][delayTermsMax]complex128
	var h, phi, v [delayTermsMax]complex128

	// The pulses at the delay: s into c, the other's into o.
	d.shift(d.t, fit.sets, d.c)
	var o []complex64
	if other != nil {
		d.shiftOther(other, fit.sets)
		o = d.o
	}

	// The normal equations, G = sum conj(phi) phi^T, h = sum conj(phi) rx.
	m := 0
	for n, z := range rx {
		m = terms(complex128(d.c[n]), o, n, &phi)
		for i := range m {
			for j := range m {
				g[i][j] += cmplx.Conj(phi[i]) * phi[j]
			}
			h[i] += cmplx.Conj(phi[i]) * complex128(z)
		}
	}
	if err := solve(&g, &h, m, &v); err != nil {
		return err
	}

	// The signal of a's term, and the residual of the whole model.
	var signal, residual float64
	for n, z := range rx {
		m = terms(complex128(d.c[n]), o, n, &phi)
		var model complex128
		for i := range m {
			model += v[i] * phi[i]
		}
		signal += norm(v[0] * phi[0])
		residual += norm(complex128(z) - model)
	}

	// The figures.
	fit.gainDB = db(cmplx.Abs(v[0]))
	fit.phaseDeg = degrees(cmplx.Phase(v[0]))
	fit.snrDB = delayPowerDB * math.Log10(signal/math.Max(residual, delayTiny))
	fit.imageDB = db(cmplx.Abs(v[0]) / math.Max(cmplx.Abs(v[1]), delayTiny))
	fit.gainImbalanceDB, fit.phaseImbalanceDeg = imbalance(v[1] / v[0])
	fit.dcDBFS = db(cmplx.Abs(v[2]) / pulseFullScale)
	if o != nil {
		fit.strayDB = db(cmplx.Abs(v[m-1]) / cmplx.Abs(v[0]))
	}
	return nil
}
