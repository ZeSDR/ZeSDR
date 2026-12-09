//
// driver.go: the driver's functions that the radio's packages call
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
// Each is one call of no-OS's AD9361 API on an initialised driver, its
// arguments and results in Go's types; ErrNotInitialized without the
// driver. A channel or a fast-lock profile is checked here, as no-OS
// indexes its memory by it unchecked; what a value means and which values
// a command takes is the calling package's, and the driver refuses what
// the chip cannot do.
//

package chip

// #include "ad9361.h"
// #include "ad9361_api.h"
import "C"

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

// Direction is a way of the radio: receive or transmit.
type Direction int

// The two directions.
const (
	RX Direction = iota
	TX
)

// The state machine's states that the radio forces (register 0x017).
const (
	EnsmAlert = C.ENSM_STATE_ALERT
	EnsmFDD   = C.ENSM_STATE_FDD
)

// The test generator's modes: off, a tone into the transmit path, a tone
// into the receive path.
const (
	BistOff      = C.BIST_DISABLE
	BistInjectTX = C.BIST_INJ_TX
	BistInjectRX = C.BIST_INJ_RX
)

// The gain control's mode the E200 uses on a receive channel: manual
// (REQ-RAD-008).
const gainManual = C.RF_GAIN_MGC

// ChannelCount is the AD9361's channels each way, numbered from 0 in the
// driver's calls.
const ChannelCount = 2

// The LO's range of the part the parameters select, the AD9361 (dev_sel):
// receive's lower end, the higher of the two, and the common upper end.
const (
	MinLOHz = C.MIN_RX_CARRIER_FREQ_HZ
	MaxLOHz = C.MAX_CARRIER_FREQ_HZ
)

// channel returns ch as the driver takes it, or EINVAL for a channel the
// chip does not have: no-OS indexes its arrays by it unchecked.
func channel(ch uint8) (C.uint8_t, error) {
	if int(ch) >= ChannelCount {
		return 0, fmt.Errorf("channel %d of %d: %w", ch, ChannelCount, syscall.EINVAL)
	}
	return C.uint8_t(ch), nil
}

// profileOf returns profile as the driver takes it, or EINVAL for one the
// chip does not have: no-OS indexes its table by it unchecked.
func profileOf(profile uint32) (C.uint32_t, error) {
	if int64(profile) >= int64(FastlockProfiles()) {
		return 0, fmt.Errorf("fast-lock profile %d of %d: %w", profile, FastlockProfiles(), syscall.EINVAL)
	}
	return C.uint32_t(profile), nil
}

// driver returns the driver, or ErrNotInitialized.
func (c *Chip) driver() (*C.struct_ad9361_rf_phy, error) {
	if c.phy == nil {
		return nil, ErrNotInitialized
	}
	return c.phy, nil
}

// LO reads the direction's LO frequency in Hz.
func (c *Chip) LO(d Direction) (uint64, error) {
	phy, err := c.driver()
	if err != nil {
		return 0, err
	}
	var hz C.uint64_t
	if d == RX {
		err = check("ad9361_get_rx_lo_freq", C.ad9361_get_rx_lo_freq(phy, &hz))
	} else {
		err = check("ad9361_get_tx_lo_freq", C.ad9361_get_tx_lo_freq(phy, &hz))
	}
	return uint64(hz), err
}

// SetLO sets the direction's LO frequency in Hz.
func (c *Chip) SetLO(d Direction, hz uint64) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	if d == RX {
		return check("ad9361_set_rx_lo_freq", C.ad9361_set_rx_lo_freq(phy, C.uint64_t(hz)))
	}
	return check("ad9361_set_tx_lo_freq", C.ad9361_set_tx_lo_freq(phy, C.uint64_t(hz)))
}

// SampleRate reads the direction's sample rate in Hz.
func (c *Chip) SampleRate(d Direction) (uint32, error) {
	phy, err := c.driver()
	if err != nil {
		return 0, err
	}
	var hz C.uint32_t
	if d == RX {
		err = check("ad9361_get_rx_sampling_freq", C.ad9361_get_rx_sampling_freq(phy, &hz))
	} else {
		err = check("ad9361_get_tx_sampling_freq", C.ad9361_get_tx_sampling_freq(phy, &hz))
	}
	return uint32(hz), err
}

// SetSampleRate sets the sample rate in Hz, both directions', as the chip
// has one clock chain. It takes the steps of no-OS's
// ad9361_set_rx_sampling_freq, which drops the chain's refusal, each
// result checked: the clock chain, then the RF bandwidths in force, set
// again for it. no-OS is used as it is (ARCH-097): its exported functions,
// not a fix of its own. A step that fails is told apart by the rate read
// back after it. Unchanged, the driver refused the chain before its first
// write: the error says the chip refuses hz. Changed, or not read, the
// chip took the new chain and a later step failed: the chains read before
// are put back with their bandwidths, and the error says that hz was not
// set and whether the rate before was restored. Returns nil, or the error of
// the step that failed, named by its function, wrapped so.
func (c *Chip) SetSampleRate(hz uint32) error {
	// The rate and the chains in force, for a restore.
	before, err := c.SampleRate(RX)
	if err != nil {
		return err
	}
	chains, err := c.ClockChain()
	if err != nil {
		return err
	}

	// The new chain, then the bandwidths for it.
	err = c.SetClockChainRate(hz)
	if err == nil {
		err = c.updateBandwidths()
	}
	if err == nil {
		return nil
	}

	// A refusal before the first write: the rate in force stays.
	if after, readErr := c.SampleRate(RX); readErr == nil && after == before {
		return fmt.Errorf("the AD9361 refuses %d Hz: %w", hz, err)
	}

	// A failure after it: the chains before put back, with their
	// bandwidths.
	restoreErr := c.SetClockChain(chains)
	if restoreErr == nil {
		restoreErr = c.updateBandwidths()
	}
	if restoreErr != nil {
		return fmt.Errorf("%d Hz not set: %w; the rate before not restored: %v", hz, err, restoreErr)
	}
	return fmt.Errorf("%d Hz not set: %w; the rate before restored", hz, err)
}

// updateBandwidths sets the RF bandwidths in force again, for the clock
// chain in force, as no-OS's ad9361_set_rx_sampling_freq does after its
// chain. Returns its error, named by the driver's function.
func (c *Chip) updateBandwidths() error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	return check("ad9361_update_rf_bandwidth",
		C.ad9361_update_rf_bandwidth(phy, phy.current_rx_bw_Hz, phy.current_tx_bw_Hz))
}

// Bandwidth reads the direction's RF bandwidth in Hz.
func (c *Chip) Bandwidth(d Direction) (uint32, error) {
	phy, err := c.driver()
	if err != nil {
		return 0, err
	}
	var hz C.uint32_t
	if d == RX {
		err = check("ad9361_get_rx_rf_bandwidth", C.ad9361_get_rx_rf_bandwidth(phy, &hz))
	} else {
		err = check("ad9361_get_tx_rf_bandwidth", C.ad9361_get_tx_rf_bandwidth(phy, &hz))
	}
	return uint32(hz), err
}

// SetBandwidth sets the direction's RF bandwidth in Hz.
func (c *Chip) SetBandwidth(d Direction, hz uint32) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	if d == RX {
		return check("ad9361_set_rx_rf_bandwidth", C.ad9361_set_rx_rf_bandwidth(phy, C.uint32_t(hz)))
	}
	return check("ad9361_set_tx_rf_bandwidth", C.ad9361_set_tx_rf_bandwidth(phy, C.uint32_t(hz)))
}

// RxGain reads receive channel ch's gain in dB (ch 0 or 1).
func (c *Chip) RxGain(ch uint8) (int32, error) {
	phy, err := c.driver()
	if err != nil {
		return 0, err
	}
	n, err := channel(ch)
	if err != nil {
		return 0, err
	}
	var db C.int32_t
	err = check("ad9361_get_rx_rf_gain", C.ad9361_get_rx_rf_gain(phy, n, &db))
	return int32(db), err
}

// SetRxGain sets receive channel ch's gain in dB by hand, its gain control
// switched to manual first (REQ-RAD-008).
func (c *Chip) SetRxGain(ch uint8, db int32) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	n, err := channel(ch)
	if err != nil {
		return err
	}
	err = check("ad9361_set_rx_gain_control_mode", C.ad9361_set_rx_gain_control_mode(phy, n, gainManual))
	if err != nil {
		return err
	}
	return check("ad9361_set_rx_rf_gain", C.ad9361_set_rx_rf_gain(phy, n, C.int32_t(db)))
}

// TxAttenuation reads transmit channel ch's attenuation in mdB.
func (c *Chip) TxAttenuation(ch uint8) (uint32, error) {
	phy, err := c.driver()
	if err != nil {
		return 0, err
	}
	n, err := channel(ch)
	if err != nil {
		return 0, err
	}
	var mdb C.uint32_t
	err = check("ad9361_get_tx_attenuation", C.ad9361_get_tx_attenuation(phy, n, &mdb))
	return uint32(mdb), err
}

// SetTxAttenuation sets transmit channel ch's attenuation in mdB.
func (c *Chip) SetTxAttenuation(ch uint8, mdb uint32) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	n, err := channel(ch)
	if err != nil {
		return err
	}
	return check("ad9361_set_tx_attenuation", C.ad9361_set_tx_attenuation(phy, n, C.uint32_t(mdb)))
}

// Temperature reads the chip's temperature in milli-degrees Celsius, as
// the chip measured it since Init. Until its first measurement is due
// (TemperatureWait after Init) the register holds what it held before, so
// nothing is read and measured is false: no read waits for it. Returns the
// temperature and whether it is a measurement, ErrNotInitialized, or the
// driver's error.
func (c *Chip) Temperature() (mc int32, measured bool, err error) {
	phy, err := c.driver()
	if err != nil {
		return 0, false, err
	}

	// No measurement yet: nothing to read.
	if time.Now().Before(c.measured) {
		return 0, false, nil
	}

	// The reading.
	var raw C.int32_t
	err = check("ad9361_get_temperature", C.ad9361_get_temperature(phy, &raw))
	return int32(raw), err == nil, err
}

// EnsmState reads the state machine's state, for RestoreEnsm.
func (c *Chip) EnsmState() (uint8, error) {
	phy, err := c.driver()
	if err != nil {
		return 0, err
	}
	return uint8(C.ad9361_ensm_get_state(phy)), nil
}

// ForceEnsm forces the state machine into state (EnsmAlert, EnsmFDD), as
// the driver does around a change of the data port's clock delay.
func (c *Chip) ForceEnsm(state uint8) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	C.ad9361_ensm_force_state(phy, C.uint8_t(state))
	return nil
}

// RestoreEnsm brings the state machine back to state, as EnsmState read
// it.
func (c *Chip) RestoreEnsm(state uint8) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	C.ad9361_ensm_restore_state(phy, C.uint8_t(state))
	return nil
}

// MuteTX mutes the transmit output (on) or lets it go.
func (c *Chip) MuteTX(on bool) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	return check("ad9361_tx_mute", C.ad9361_tx_mute(phy, flag(on)))
}

// Tone sets the test generator: mode (BistOff, BistInjectTX,
// BistInjectRX), its frequency index, its level in dB below full scale
// and its channels' mask, as ad9361_bist_tone takes them.
func (c *Chip) Tone(mode uint32, frequency, levelDB, mask uint32) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	return check("ad9361_bist_tone", C.ad9361_bist_tone(phy, C.enum_ad9361_bist_mode(mode),
		C.uint32_t(frequency), C.uint32_t(levelDB), C.uint32_t(mask)))
}

// Loopback switches the chip's digital loopback from the transmit to the
// receive port on or off.
func (c *Chip) Loopback(on bool) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	return check("ad9361_bist_loopback", C.ad9361_bist_loopback(phy, C.int32_t(flag(on))))
}

// FastlockProfiles returns the number of receive fast-lock profiles.
func FastlockProfiles() int {
	var f C.struct_ad9361_fastlock
	return len(f.entry[0])
}

// StoreFastlock stores the receive synthesizer's present setting as
// profile.
func (c *Chip) StoreFastlock(profile uint32) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	n, err := profileOf(profile)
	if err != nil {
		return err
	}
	return check("ad9361_rx_fastlock_store", C.ad9361_rx_fastlock_store(phy, n))
}

// RecallFastlock recalls receive profile, which also hands the profiles'
// selection to the control pins (rx_fastlock_pincontrol_enable).
func (c *Chip) RecallFastlock(profile uint32) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	n, err := profileOf(profile)
	if err != nil {
		return err
	}
	return check("ad9361_rx_fastlock_recall", C.ad9361_rx_fastlock_recall(phy, n))
}

// FastlockStored says whether receive profile holds a stored setting.
func (c *Chip) FastlockStored(profile uint32) bool {
	return c.phy != nil && int(profile) < FastlockProfiles() &&
		c.phy.fastlock.entry[0][profile].flags == C.FASTLOOK_INIT
}

// Tracking switches the receive DC offset (RF and baseband) and
// quadrature tracking on or off together.
func (c *Chip) Tracking(on bool) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	if err := check("ad9361_set_rx_rfdc_track_en_dis", C.ad9361_set_rx_rfdc_track_en_dis(phy, C.uint8_t(flag(on)))); err != nil {
		return err
	}
	if err := check("ad9361_set_rx_bbdc_track_en_dis", C.ad9361_set_rx_bbdc_track_en_dis(phy, C.uint8_t(flag(on)))); err != nil {
		return err
	}
	return check("ad9361_set_rx_quad_track_en_dis", C.ad9361_set_rx_quad_track_en_dis(phy, C.uint8_t(flag(on))))
}

// SetClockChainRate sets the receive and transmit clock chains for a
// sample rate of hz, as the driver's digital tuning does.
func (c *Chip) SetClockChainRate(hz uint32) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	return check("ad9361_set_trx_clock_chain_freq", C.ad9361_set_trx_clock_chain_freq(phy, C.uint32_t(hz)))
}

// ClockChain is the receive and transmit clock chains in force, as
// ClockChain reads them for SetClockChain to put back.
type ClockChain struct {
	rx [C.NUM_RX_CLOCKS]C.uint32_t
	tx [C.NUM_TX_CLOCKS]C.uint32_t
}

// ClockChain reads the clock chains in force: those of init, or of the
// last rate set.
func (c *Chip) ClockChain() (ClockChain, error) {
	var k ClockChain
	phy, err := c.driver()
	if err != nil {
		return k, err
	}
	return k, check("ad9361_get_trx_clock_chain", C.ad9361_get_trx_clock_chain(phy, &k.rx[0], &k.tx[0]))
}

// SetClockChain sets the clock chains back as ClockChain read them.
func (c *Chip) SetClockChain(k ClockChain) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	return check("ad9361_set_trx_clock_chain", C.ad9361_set_trx_clock_chain(phy, &k.rx[0], &k.tx[0]))
}

// SetInterfaceDelays sets the delay registers' values the driver holds,
// which it writes at its next initialisation of the data port; the
// registers themselves are written with WriteRegister.
func (c *Chip) SetInterfaceDelays(rx, tx uint8) error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	phy.pdata.port_ctrl.rx_clk_data_delay = C.uint8_t(rx)
	phy.pdata.port_ctrl.tx_clk_data_delay = C.uint8_t(tx)
	return nil
}

// Widest returns the start and the length of the longest run of passing
// points (0) in failed, the data port's sweep of one delay, as the
// driver's digital tuning finds it; a length of 0 when none passes.
func Widest(failed []bool) (start, length uint32) {
	// The sweep as the driver takes it: a byte per point.
	if len(failed) == 0 {
		return 0, 0
	}
	field := make([]C.uint8_t, len(failed))
	for i, f := range failed {
		field[i] = C.uint8_t(flag(f))
	}

	// The driver's search.
	var at C.uint32_t
	n := C.ad9361_find_opt((*C.uint8_t)(unsafe.Pointer(&field[0])), C.uint32_t(len(field)), &at)
	return uint32(at), uint32(n)
}

// flag returns on as no-OS takes a switch: 1 or 0.
func flag(on bool) C.uint32_t {
	if on {
		return 1
	}
	return 0
}
