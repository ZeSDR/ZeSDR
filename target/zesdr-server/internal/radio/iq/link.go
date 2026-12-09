//
// link.go: the on-board link: the stream's packets sent and taken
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

// A run's own UDP socket, bound at Linux's end of the on-board link on
// slot 1's port and connected to the slots' end, so that it takes the
// stream's packets alone (a stream takes packets only from
// its one remote). Packets are made and read through the IQ format's
// generated accessors (FMT-001); samples are complex numbers here, 12-bit
// integers only in the packet .

package iq

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/bits"
	stdnet "net"
	"os"
	"syscall"
	"time"

	"zesdr-server/api"
	radionet "zesdr-server/internal/radio/net"
	"zesdr-server/internal/radio/port"
	"zesdr-server/internal/regs"
)

const (
	// receiveBuffer is the socket's receive buffer asked for; the kernel
	// caps it at rmem_max.
	receiveBuffer = 8 << 20
	// linkPayloadMax is the largest payload a slot takes.
	linkPayloadMax = regs.NetSdrPacketMax - regs.SlotUdpHeaders
	// readSlice is the longest single wait for a packet, so that a
	// cancelled call ends within it.
	readSlice = 10 * time.Millisecond
	// sampleMax and sampleMin are a 12-bit sample's ends.
	sampleMax = 1<<(api.IqSampleIBits-1) - 1
	sampleMin = -(1 << (api.IqSampleIBits - 1))
)

// link is one run's socket on the on-board link.
type link struct {
	conn    *stdnet.UDPConn
	payload int
	packet  []byte
}

// received is what a collect took: the first set's counter, the sets and
// packets, and the gaps between packets that did not follow on.
type received struct {
	counter       uint64
	sets, packets int
	gaps          uint32
}

// channelCount returns a mask's channels.
func channelCount(mask uint32) int {
	return bits.OnesCount32(mask)
}

// setsIn returns the sets of channels channels a payload of payload bytes
// holds; 0 for none.
func setsIn(payload, channels int) int {
	if channels == 0 || payload <= api.IqHeaderSize {
		return 0
	}
	return (payload - api.IqHeaderSize) / (api.IqSampleSize * channels)
}

// sample returns x rounded to a 12-bit sample, clipped at its ends.
func sample(x float32) int16 {
	return int16(math.Max(sampleMin, math.Min(sampleMax, math.Round(float64(x)))))
}

// openLink opens a socket on the on-board link for slot 1's port, its
// payload the slot's now. Returns the link, or an error: EMSGSIZE for a
// payload that holds no set of both channels.
func openLink(p *port.Port, slotPort uint16) (*link, error) {
	// The payload, then the socket at Linux's end, connected.
	payload := min(int(radionet.Payload(p.Blocks())), linkPayloadMax)
	if setsIn(payload, api.IqChannelsMax) == 0 {
		return nil, fmt.Errorf("a payload of %d bytes holds no sample set: %w", payload, syscall.EMSGSIZE)
	}
	local, peer := p.Link(slotPort)
	conn, err := stdnet.DialUDP("udp4", stdnet.UDPAddrFromAddrPort(local), stdnet.UDPAddrFromAddrPort(peer))
	if err != nil {
		return nil, err
	}
	conn.SetReadBuffer(receiveBuffer)
	return &link{conn: conn, payload: payload, packet: make([]byte, linkPayloadMax)}, nil
}

// close closes the socket.
func (l *link) close() {
	l.conn.Close()
}

// send sends one packet of sets sets on mask's channels, samples per set
// channel by channel, played from counter (0: at once). Returns an error
// for a packet that is no packet of the link's payload, or the socket's.
func (l *link) send(counter uint64, mask uint32, samples []complex64, sets int) error {
	packet, err := l.pack(l.packet, counter, mask, samples, sets)
	if err != nil {
		return err
	}
	_, err = l.conn.Write(packet)
	return err
}

// pack packs one packet of sets sets on mask's channels into buffer,
// samples per set channel by channel, played from counter (0: at once).
// Returns the packet, buffer's start, or an error for a packet that is no
// packet of the link's payload or does not fit buffer.
func (l *link) pack(buffer []byte, counter uint64, mask uint32, samples []complex64, sets int) ([]byte, error) {
	// The packet checked: its channels, its sets within the payload.
	n := channelCount(mask)
	if n == 0 || mask > channelsMax || sets < 1 || sets > setsIn(l.payload, n) || len(samples) < sets*n ||
		len(buffer) < api.IqHeaderSize+sets*n*api.IqSampleSize {
		return nil, fmt.Errorf("a packet of %d sets on channels %d: %w", sets, mask, syscall.EINVAL)
	}

	// The header, then each sample packed.
	packet := buffer[:api.IqHeaderSize+sets*n*api.IqSampleSize]
	api.IqSetType(packet, api.PacketTypeIqSamples)
	api.IqSetFreeKb(packet, api.IqFreeKbMore)
	api.IqSetSets(packet, uint16(sets))
	api.IqSetChannels(packet, uint16(mask))
	api.IqSetCounter(packet, counter)
	for i, x := range samples[:sets*n] {
		at := api.IqHeaderSize + i*api.IqSampleSize
		api.IqSamplePack(packet[at:at+api.IqSampleSize], sample(real(x)), sample(imag(x)))
	}
	return packet, nil
}

// collect takes sample packets of mask's channels into out until sets
// sets are there, at most until deadline: a packet that is no whole
// sample packet of mask is passed over. Returns what it took; ETIMEDOUT
// at the deadline, ctx's error once ctx is done, or the socket's.
func (l *link) collect(ctx context.Context, mask uint32, out []complex64, sets int, deadline time.Time) (received, error) {
	var got received
	var next uint64
	n := channelCount(mask)
	for got.sets < sets {
		// A read of one slice at most, the deadline and ctx looked at.
		if err := ctx.Err(); err != nil {
			return got, err
		}
		if time.Now().After(deadline) {
			return got, fmt.Errorf("%d of %d sets received: %w", got.sets, sets, syscall.ETIMEDOUT)
		}
		wait := time.Now().Add(readSlice)
		if deadline.Before(wait) {
			wait = deadline
		}
		l.conn.SetReadDeadline(wait)
		length, err := l.conn.Read(l.packet)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			continue
		}
		if err != nil {
			return got, err
		}

		// A whole packet of mask, its samples as many as there is room for.
		counter, taken, ok := take(l.packet[:length], mask, out[got.sets*n:], sets-got.sets)
		if !ok {
			continue
		}
		if got.packets > 0 && counter != next {
			got.gaps++
		}
		if got.packets == 0 {
			got.counter = counter
		}
		next = counter + uint64(taken)
		got.packets++
		got.sets += taken
	}
	return got, nil
}

// take reads packet, a sample packet of mask's channels whose length is
// its header's, into out, at most room sets. Returns its first set's
// counter, the sets taken, and false for anything else.
func take(packet []byte, mask uint32, out []complex64, room int) (uint64, int, bool) {
	// The header against the packet's length.
	n := channelCount(mask)
	if len(packet) < api.IqHeaderSize || api.IqGetType(packet) != api.PacketTypeIqSamples ||
		uint32(api.IqGetChannels(packet)) != mask {
		return 0, 0, false
	}
	count := int(api.IqGetSets(packet))
	if count == 0 || len(packet) != api.IqHeaderSize+count*n*api.IqSampleSize {
		return 0, 0, false
	}

	// Its samples.
	count = min(count, room)
	for i := range count * n {
		at := api.IqHeaderSize + i*api.IqSampleSize
		re, im := api.IqSampleUnpack(packet[at : at+api.IqSampleSize])
		out[i] = complex(float32(re), float32(im))
	}
	return api.IqGetCounter(packet), count, true
}
