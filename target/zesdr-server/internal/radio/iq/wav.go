//
// wav.go: WAV files: the samples a client sends, and those it gets back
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

// A WAV file holds an IQ channel as two 16-bit PCM channels, I and Q, a
// 12-bit sample in the upper 12 bits (16 times its value). A file comes in
// a request's bytes and goes out in a reply's: the server opens no file
// (ARCH-102). Every chunk's length is checked against what is there before
// it is read (what comes from outside is not trusted).

package iq

import (
	"encoding/binary"
	"errors"
	"fmt"
	"syscall"

	"zesdr-server/api"
)

const (
	// wavSetsMax is the most sample sets a file holds.
	wavSetsMax = 1 << 20
	// formatPCM is the fmt chunk's PCM format; formatSize its fields.
	formatPCM, formatSize = 1, 16
	// The fmt chunk's fields' offsets.
	fmtChannels, fmtRate, fmtByteRate, fmtAlign, fmtBits = 2, 4, 8, 12, 14
	// wavBits is a sample's bits in a file, parts the WAV channels an IQ
	// channel has (I and Q), shift what a 12-bit sample is multiplied by.
	wavBits, parts, shift = 16, 2, 16
	// bytesPerSample is a WAV channel's sample's bytes.
	bytesPerSample = wavBits / 8
	// riffHeader is "RIFF", its size and "WAVE"; chunkHeader an ID and its
	// size.
	riffHeader, chunkHeader = 12, 8
	// headerSize is a written file's header: RIFF, fmt and data's.
	headerSize = riffHeader + chunkHeader + formatSize + chunkHeader
)

// errWAV is a file that is no WAV file the server takes.
var errWAV = errors.New("no WAV file of 16-bit PCM IQ samples")

// wav is a file's samples: per set its channels' samples, and the rate.
type wav struct {
	channels int
	samples  []complex64
	rate     uint32
}

// sets returns the file's sample sets.
func (w *wav) sets() int {
	return len(w.samples) / w.channels
}

// readWAV reads a WAV file from data: RIFF, a fmt chunk of PCM at 16 bits
// with 2 or 4 channels, a data chunk of whole sets; other chunks skipped.
// Returns the samples, or an error wrapping EINVAL (EFBIG for more than
// wavSetsMax sets) with its reason.
func readWAV(data []byte) (*wav, error) {
	// RIFF and WAVE.
	if len(data) < riffHeader || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, invalidWAV("no RIFF WAVE header")
	}
	w := &wav{}
	for at := riffHeader; ; {
		// A chunk's header, its size within the file.
		if len(data)-at < chunkHeader {
			return nil, invalidWAV("no data chunk")
		}
		id, size := string(data[at:at+4]), uint64(binary.LittleEndian.Uint32(data[at+4:]))
		at += chunkHeader
		if size > uint64(len(data)-at) {
			return nil, invalidWAV("a chunk runs past the file's end")
		}
		chunk := data[at : at+int(size)]

		// The format, the samples, or a chunk passed over (with its pad).
		switch id {
		case "fmt ":
			if err := w.format(chunk); err != nil {
				return nil, err
			}
		case "data":
			if w.channels == 0 {
				return nil, invalidWAV("the data chunk before the fmt chunk")
			}
			if err := w.data(chunk); err != nil {
				return nil, err
			}
			return w, nil
		}
		at += int(size + size&1)
		if at > len(data) {
			return nil, invalidWAV("a chunk's pad runs past the file's end")
		}
	}
}

// format takes the fmt chunk: PCM, 16 bits, 2 or 4 channels, its sizes in
// agreement.
func (w *wav) format(chunk []byte) error {
	if len(chunk) < formatSize {
		return invalidWAV("the fmt chunk is short")
	}
	le := binary.LittleEndian
	n := int(le.Uint16(chunk[fmtChannels:]))
	rate := le.Uint32(chunk[fmtRate:])
	switch {
	case le.Uint16(chunk) != formatPCM:
		return invalidWAV("not PCM")
	case le.Uint16(chunk[fmtBits:]) != wavBits:
		return invalidWAV("not 16 bits a sample")
	case n != parts && n != parts*api.IqChannelsMax:
		return invalidWAV("not 2 or 4 channels (I and Q of one or two channels)")
	case int(le.Uint16(chunk[fmtAlign:])) != n*bytesPerSample ||
		uint64(le.Uint32(chunk[fmtByteRate:])) != uint64(rate)*uint64(n)*bytesPerSample:
		return invalidWAV("the fmt chunk's sizes disagree")
	}
	w.channels, w.rate = n/parts, rate
	return nil
}

// data takes the data chunk: whole sets, at most wavSetsMax.
func (w *wav) data(chunk []byte) error {
	frame := w.channels * parts * bytesPerSample
	if len(chunk)%frame != 0 {
		return invalidWAV("the data chunk ends inside a sample set")
	}
	if len(chunk)/frame > wavSetsMax {
		return fmt.Errorf("more than %d sample sets: %w", wavSetsMax, syscall.EFBIG)
	}
	w.samples = make([]complex64, len(chunk)/(parts*bytesPerSample))
	for i := range w.samples {
		at := i * parts * bytesPerSample
		re := int16(binary.LittleEndian.Uint16(chunk[at:]))
		im := int16(binary.LittleEndian.Uint16(chunk[at+bytesPerSample:]))
		w.samples[i] = complex(float32(sample(float32(re)/shift)), float32(sample(float32(im)/shift)))
	}
	return nil
}

// bytes returns the file: RIFF, the fmt chunk and the data chunk, each
// 12-bit sample 16 times its value.
func (w *wav) bytes() []byte {
	// The header.
	n := w.channels * parts
	size := len(w.samples) * parts * bytesPerSample
	out := make([]byte, headerSize, headerSize+size)
	le := binary.LittleEndian
	copy(out[0:], "RIFF")
	le.PutUint32(out[4:], uint32(headerSize-chunkHeader+size))
	copy(out[8:], "WAVEfmt ")
	le.PutUint32(out[16:], formatSize)
	format := out[riffHeader+chunkHeader:]
	le.PutUint16(format, formatPCM)
	le.PutUint16(format[fmtChannels:], uint16(n))
	le.PutUint32(format[fmtRate:], w.rate)
	le.PutUint32(format[fmtByteRate:], w.rate*uint32(n)*bytesPerSample)
	le.PutUint16(format[fmtAlign:], uint16(n*bytesPerSample))
	le.PutUint16(format[fmtBits:], wavBits)
	copy(out[headerSize-chunkHeader:], "data")
	le.PutUint32(out[headerSize-4:], uint32(size))

	// The samples.
	for _, x := range w.samples {
		out = le.AppendUint16(out, uint16(int16(sample(real(x)))*shift))
		out = le.AppendUint16(out, uint16(int16(sample(imag(x)))*shift))
	}
	return out
}

// invalidWAV returns errWAV with its reason, wrapping EINVAL.
func invalidWAV(reason string) error {
	return fmt.Errorf("%w: %s: %w", errWAV, reason, syscall.EINVAL)
}
