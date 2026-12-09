//
// fft.go: the complex FFT of loopdelay's estimate (ARCH-142)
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

// An iterative radix-2 FFT over slices of complex64 (ARCH-142): a plan is
// made once for each size, a power of two from 2 to 65536, its twiddles
// computed in float64 and its bit-reversed order as a table. A transform
// puts its input into bit-reversed order and runs the butterflies in place,
// with no allocation; the inverse is scaled by 1/n and undoes the forward.
// A plan is only read by its transforms: goroutines may share it.

package selftest

import (
	"fmt"
	"math"
	"math/bits"
)

const (
	// fftSizeMin and fftSizeMax are a plan's fewest and most points.
	fftSizeMin, fftSizeMax = 2, 65536
	// fftTurn is a full turn, in radians.
	fftTurn = 2 * math.Pi
	// fftIndexBits is the width of a bit-reversed index's word.
	fftIndexBits = 32
)

// fft is a plan of the transforms of one size.
type fft struct {
	// size is the points of a transform.
	size int
	// forward holds e^(-j 2 pi k / size) for k below size / 2, inverse
	// their conjugates.
	forward, inverse []complex64
	// reversed holds each index's bit-reversed index.
	reversed []uint32
	// scale is 1 / size, the inverse's scale.
	scale float32
}

// newFFT makes the plan of transforms of n points, n a power of two from
// fftSizeMin to fftSizeMax. Returns the plan, or an error naming the sizes.
func newFFT(n int) (*fft, error) {
	// The size.
	if n < fftSizeMin || n > fftSizeMax || n&(n-1) != 0 {
		return nil, fmt.Errorf("an FFT of %d points: a power of two from %d to %d", n, fftSizeMin, fftSizeMax)
	}
	f := &fft{size: n, forward: make([]complex64, n/2), inverse: make([]complex64, n/2),
		reversed: make([]uint32, n), scale: float32(1 / float64(n))}

	// The twiddles, in float64, each rounded once.
	for k := range n / 2 {
		sin, cos := math.Sincos(-fftTurn * float64(k) / float64(n))
		f.forward[k] = complex(float32(cos), float32(sin))
		f.inverse[k] = complex(float32(cos), -float32(sin))
	}

	// The bit-reversed order.
	shift := fftIndexBits - bits.TrailingZeros(uint(n))
	for i := range n {
		f.reversed[i] = bits.Reverse32(uint32(i)) >> shift
	}
	return f, nil
}

// Forward writes the transform of src into dst, both of the plan's size;
// dst may be src itself, but no other slice that overlaps it. It panics on
// another length.
func (f *fft) Forward(dst, src []complex64) {
	f.transform(dst, src, f.forward)
}

// Inverse writes the inverse transform of src, scaled by 1 / size, into
// dst, both of the plan's size; dst may be src itself, but no other slice
// that overlaps it. It panics on another length.
func (f *fft) Inverse(dst, src []complex64) {
	// The transform with the conjugate twiddles, then the scale.
	f.transform(dst, src, f.inverse)
	for i, v := range dst {
		dst[i] = complex(real(v)*f.scale, imag(v)*f.scale)
	}
}

// transform writes the transform of src with the twiddles into dst: src
// in bit-reversed order, then the butterflies of each stage in place.
func (f *fft) transform(dst, src, twiddle []complex64) {
	// The lengths.
	if len(dst) != f.size || len(src) != f.size {
		panic(fmt.Sprintf("an FFT of %d points given %d and %d", f.size, len(dst), len(src)))
	}

	// The bit-reversed order: swapped in place, or copied across.
	if &dst[0] == &src[0] {
		for i, r := range f.reversed {
			if i < int(r) {
				dst[i], dst[r] = dst[r], dst[i]
			}
		}
	} else {
		for i, r := range f.reversed {
			dst[r] = src[i]
		}
	}

	// The stages: blocks of 2 * half points, each butterfly's twiddle
	// e^(-j 2 pi k / (2 * half)), every stride-th of the table.
	for half := 1; half < f.size; half *= 2 {
		stride := f.size / (2 * half)
		for start := 0; start < f.size; start += 2 * half {
			lo, hi := dst[start:start+half], dst[start+half:start+2*half]
			for k := range lo {
				a, b := lo[k], hi[k]*twiddle[k*stride]
				lo[k], hi[k] = a+b, a-b
			}
		}
	}
}
