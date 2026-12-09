//
// xadc.go: the FPGA's sensors, read from Linux's XADC driver in sysfs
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

// The driver offers each channel as files of its stem: raw, the
// converter's code; scale, a unit per code; and for the temperature
// offset, in codes. A reading is (raw + offset) × scale, in IIO's units:
// thousandths of a degree Celsius and millivolts, rounded to the nearest
// whole. Every file is checked
// before its value is used: a number, finite, and a reading within the
// reply's field.

package xadc

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"zesdr-server/api"
)

// Devices is the directory where Linux lists its IIO devices.
const Devices = "/sys/bus/iio/devices"

// The device: its entry's prefix, beside the triggers' entries, and the
// name the XADC's driver gives it.
const (
	devicePrefix = "iio:device"
	deviceName   = "xadc"
)

// The files of a channel, after its stem.
const (
	fileRaw    = "_raw"
	fileScale  = "_scale"
	fileOffset = "_offset"
)

// The temperature's stem, the one channel with an offset.
const temperatureStem = "in_temp0"

// XADC reads the FPGA's sensors from a directory of IIO devices.
type XADC struct {
	devices string
}

// New returns the XADC read from devices, a directory of IIO devices:
// Devices on the board.
func New(devices string) *XADC {
	return &XADC{devices: devices}
}

// Read returns the FPGA's readings. Returns nil and no error where the
// directory holds no device named xadc, or is not there; an error naming
// the file that cannot be read, holds no number or gives a reading out of
// its field's range.
func (x *XADC) Read() (*api.FpgaReadings, error) {
	// The device, by its name.
	dir, err := x.find()
	if dir == "" || err != nil {
		return nil, err
	}

	// The temperature, signed, with its offset.
	r := &api.FpgaReadings{}
	temperature, err := reading(dir, temperatureStem, true, math.MinInt32, math.MaxInt32)
	if err != nil {
		return nil, err
	}
	r.TemperatureMc = int32(temperature)

	// The supplies, by the stems the driver names them with.
	for _, v := range []struct {
		stem string
		to   *uint32
	}{
		{"in_voltage0_vccint", &r.VccintMv}, {"in_voltage1_vccaux", &r.VccauxMv},
		{"in_voltage2_vccbram", &r.VccbramMv}, {"in_voltage3_vccpint", &r.VccpintMv},
		{"in_voltage4_vccpaux", &r.VccpauxMv}, {"in_voltage5_vccoddr", &r.VccoddrMv},
	} {
		mv, err := reading(dir, v.stem, false, 0, math.MaxUint32)
		if err != nil {
			return nil, err
		}
		*v.to = uint32(mv)
	}
	return r, nil
}

// find returns the directory of the device named xadc, "" where there is
// none or no directory of devices; an error where the directory cannot be
// listed. A device whose name cannot be read is not the XADC.
func (x *XADC) find() (string, error) {
	entries, err := os.ReadDir(x.devices)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), devicePrefix) {
			continue
		}
		dir := filepath.Join(x.devices, e.Name())
		name, err := os.ReadFile(filepath.Join(dir, "name"))
		if err == nil && strings.TrimSpace(string(name)) == deviceName {
			return dir, nil
		}
	}
	return "", nil
}

// reading returns the channel stem's reading in dir, (raw + offset) ×
// scale rounded, the offset 0 unless withOffset; an error where a file
// cannot be read or holds no number, or where the reading lies outside
// low to high.
func reading(dir, stem string, withOffset bool, low, high float64) (int64, error) {
	// Its files' numbers.
	raw, err := number(filepath.Join(dir, stem+fileRaw))
	if err != nil {
		return 0, err
	}
	scale, err := number(filepath.Join(dir, stem+fileScale))
	if err != nil {
		return 0, err
	}
	offset := 0.0
	if withOffset {
		if offset, err = number(filepath.Join(dir, stem+fileOffset)); err != nil {
			return 0, err
		}
	}

	// The reading, within its field's range.
	value := math.Round((raw + offset) * scale)
	if !(value >= low && value <= high) {
		return 0, fmt.Errorf("%s: (%v + %v) × %v is out of %v to %v", filepath.Join(dir, stem), raw, offset, scale, low, high)
	}
	return int64(value), nil
}

// number returns the finite number the file at path holds, as sysfs
// writes it: decimal, with a fraction or not, and a newline.
func number(path string) (float64, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(string(text)), 64)
	if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
		return 0, fmt.Errorf("%s holds no number: %q", path, strings.TrimSpace(string(text)))
	}
	return n, nil
}
