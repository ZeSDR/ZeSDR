//
// pulse.go: loopdelay's test pulse, a Hamming-windowed sinc (ARCH-142)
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

// The pulse in a sample's units, each part rounded to a whole number as a
// packet carries it:
//
//	z[n] = level * full scale * w[n] * sinc(width * m) * e^(j 2 pi center m),
//	m = n - sets / 2,  w[n] = 0.54 - 0.46 cos(2 pi n / (sets - 1)),
//
// sinc the normalised one, sin(pi x) / (pi x); width and center fractions
// of the sample rate. loopdelay's pulse fills 0 to pulseWidth of the rate,
// its peak at pulseLevel of full scale: 256 sets for one transmit channel,
// 128 for each of two, the second channel's pulseSecondSets later. Each
// channel's pulse is a column of a packet's sets, zeros after it.

package selftest

import (
	"fmt"
	"math"
	"math/cmplx"

	"zesdr-server/api"
)

const (
	// pulseSetsOne and pulseSetsTwo are a pulse's sets, one transmit
	// channel sent and each of two.
	pulseSetsOne, pulseSetsTwo = 256, 128
	// pulseSecondSets is the second channel's pulse's start, in sets.
	pulseSecondSets = 24
	// pulseWidth is the pulse's band, a fraction of the sample rate.
	pulseWidth = 9.0 / 30.72
	// pulseCenter is the band's centre: one sideband, 0 to pulseWidth.
	pulseCenter = pulseWidth / 2
	// pulseLevel is the peak's magnitude, a fraction of full scale.
	pulseLevel = 0.5
	// pulseFullScale is a sample part's largest value.
	pulseFullScale = 1<<(api.IqSampleIBits-1) - 1
	// pulseHammingA and pulseHammingB are the Hamming window's terms.
	pulseHammingA, pulseHammingB = 0.54, 0.46
	// pulseChannelsMax is the most transmit channels.
	pulseChannelsMax = 2
)

// pulseSinc fills z with the windowed sinc of width, shifted by center
// (both fractions of the sample rate), its peak at level of full scale on
// the middle set, each part rounded half away from zero.
func pulseSinc(z []complex64, width, center, level float64) {
	sets := len(z)
	for n := range z {
		// m counts from the middle set; the window is 1 for one set.
		m := float64(n - sets/2)
		window := 1.0
		if sets > 1 {
			window = pulseHammingA - pulseHammingB*math.Cos(fftTurn*float64(n)/float64(sets-1))
		}

		// The sinc, its band shifted by center, in float64, then rounded.
		v := complex(level*pulseFullScale*window*sinc(width*m), 0) *
			cmplx.Exp(complex(0, fftTurn*center*m))
		z[n] = complex(float32(math.Round(real(v))), float32(math.Round(imag(v))))
	}
}

// sinc returns sin(pi x) / (pi x), 1 at 0.
func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	return math.Sin(math.Pi*x) / (math.Pi * x)
}

// pulseColumns returns loopdelay's pulse of each of channels transmit
// channels (1 or 2) in a column of sets sets: the second channel's
// pulseSecondSets later, zeros after each. Returns an error for another
// number of channels, or for sets too few for the pulse and that offset.
func pulseColumns(channels, sets int) ([][]complex64, error) {
	// The pulse's length for the channels, and the room for it.
	if channels < 1 || channels > pulseChannelsMax {
		return nil, fmt.Errorf("a pulse for %d channels: 1 or %d", channels, pulseChannelsMax)
	}
	length := pulseSetsOne
	if channels == pulseChannelsMax {
		length = pulseSetsTwo
	}
	if sets < length+pulseSecondSets {
		return nil, fmt.Errorf("a pulse of %d sets in %d: %d or more", length, sets, length+pulseSecondSets)
	}

	// Each channel's column, its pulse from c * pulseSecondSets on.
	columns := make([][]complex64, channels)
	for c := range columns {
		columns[c] = make([]complex64, sets)
		start := c * pulseSecondSets
		pulseSinc(columns[c][start:start+length], pulseWidth, pulseCenter, pulseLevel)
	}
	return columns, nil
}
