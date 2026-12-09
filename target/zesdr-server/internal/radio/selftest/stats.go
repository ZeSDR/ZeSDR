//
// stats.go: the median and the spread of loopdelay's figures (ARCH-142)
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

// The figures of a run of values: the median (the middle value, or the
// mean of the two middle ones), the sample standard deviation (n - 1 in
// the denominator; 0 for one value), the least and the largest; and the
// standard error of the mean of the batches' estimates, their deviation
// over the square root of their number (ARCH-142).

package selftest

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// statsBatchesMin is the fewest values a standard error is taken of.
const statsBatchesMin = 2

var (
	// errNoValues refuses the figures of no values.
	errNoValues = errors.New("no values to take figures of")
	// errOneBatch refuses a standard error of fewer than statsBatchesMin
	// values.
	errOneBatch = fmt.Errorf("a standard error of fewer than %d values", statsBatchesMin)
)

// stats is the figures of a run of values.
type stats struct {
	// median is the middle value, or the mean of the two middle ones.
	median float64
	// deviation is the sample standard deviation, 0 for one value.
	deviation float64
	// min and max are the least and the largest value.
	min, max float64
}

// statsOf returns the figures of values, which it leaves as they are.
// Returns errNoValues for none.
func statsOf(values []float64) (stats, error) {
	n := len(values)
	if n == 0 {
		return stats{}, errNoValues
	}

	// The mean, each value divided before it is added, then the squared
	// distances from it.
	var mean, sum float64
	for _, v := range values {
		mean += v / float64(n)
	}
	for _, v := range values {
		sum += (v - mean) * (v - mean)
	}

	// The median and the ends, of a sorted copy.
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	out := stats{median: sorted[n/2], min: sorted[0], max: sorted[n-1]}
	if n%2 == 0 {
		out.median = (sorted[n/2-1] + sorted[n/2]) / 2
	}

	// The deviation, n - 1 in the denominator.
	if n > 1 {
		out.deviation = math.Sqrt(sum / float64(n-1))
	}
	return out, nil
}

// standardError returns the standard error of the mean of the batches'
// estimates: their sample standard deviation over the square root of their
// number. Returns errNoValues for none, errOneBatch for fewer than
// statsBatchesMin.
func standardError(estimates []float64) (float64, error) {
	// The figures of at least statsBatchesMin estimates.
	s, err := statsOf(estimates)
	switch {
	case err != nil:
		return 0, err
	case len(estimates) < statsBatchesMin:
		return 0, errOneBatch
	}

	// The deviation over the square root of their number.
	return s.deviation / math.Sqrt(float64(len(estimates))), nil
}
