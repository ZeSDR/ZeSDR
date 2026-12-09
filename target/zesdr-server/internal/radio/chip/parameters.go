//
// parameters.go: the boards' parameters of no-OS's initialisation
//
// Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
//    developed at Bitqan Systems Design (bitqan.ae)
//         From Idea to Manufacturable Product
// Copyright 2013(c) Analog Devices, Inc., for the parameters' values
//    @author DBogdan (dragos.bogdan@analog.com)
//
// SPDX-License-Identifier: Apache-2.0 AND BSD-3-Clause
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
// The parameters' values are Analog Devices' (no-OS's default_init_param)
// but where marked as the E200's, under ADI's BSD-3-Clause licence
// (no-OS's LICENSE_BSD), which their notice above keeps.
//
// Translated into Go from no-OS's projects/ad9361/src/main.c
// (3rdparty.md). The AD9361's settings on the AntSDR E200, field by field
// as no-OS's AD9361_InitParam names them (each one's device-tree property
// is the field's name with dashes), with the platform's SPI and RESETB:
// the shim's tables and the Chip's Bus. Every field not set here is 0; the
// E200's own choices (MicroPhase's) carry their reasons, the rest are
// ADI's defaults. The PlutoSky R2 takes the same (ARCH-128). The data port
// is LVDS on both boards (ARCH-132): its delays are the R2's factory
// firmware's device tree's, which names neither a full port nor a port
// swap; its LVDS inversions, which that device tree leaves out, are
// no-OS's own defaults, which the vendor's no-OS project for the R2 keeps.
//

package chip

// #include "ad9361_api.h"
// #include "shim.h"
import "C"

import "unsafe"

// InitRateHz is the sample rate Init sets, the last of the path clocks.
const InitRateHz = 30_720_000

// The E200's figures, the R2's too (ARCH-128): its 40 MHz TCXO, which
// drives XTALN; the receive and transmit synthesizers' first frequencies
// (transmit MicroPhase's 2.45 GHz); the path clocks, from the BBPLL to the
// sample rate, of InitRateHz; the RF bandwidths and the transmit
// attenuation.
const (
	e200ReferenceHz   = 40_000_000
	e200RxLOHz        = 2_400_000_000
	e200TxLOHz        = 2_450_000_000
	e200RFBandwidthHz = 18_000_000
	e200TxAttenuation = 10_000 // mdB
)

var (
	e200RxPathClocks = [6]C.uint32_t{983_040_000, 245_760_000, 122_880_000, 61_440_000, InitRateHz, InitRateHz}
	e200TxPathClocks = [6]C.uint32_t{983_040_000, 122_880_000, 122_880_000, 61_440_000, InitRateHz, InitRateHz}
)

// The data port's delays, the R2's factory firmware's, as rx_data_delay,
// tx_fb_clock_delay and tx_data_delay take them: a start, which tune
// replaces at every power-up.
const lvdsRxDataDelay, lvdsTxFBClockDelay, lvdsTxDataDelay = 4, 7, 9

// noLine is the number of a line the E200 does not wire: no-OS asks for
// none.
const noLine = -1

// parameters returns the board's init parameters, the data port LVDS,
// the SPI port and RESETB the Chip's Bus.
func (c *Chip) parameters() C.AD9361_InitParam {
	var p C.AD9361_InitParam

	// The device, the reference clock, the base configuration: 2R2T, FDD
	// in its independent mode, in which ENABLE switches the receive chain
	// and TXNRX the transmit chain each by itself, both driven by the
	// gateware's enable register; ensm_enable_txnrx_control_enable stays
	// 0, as the driver refuses it with this mode.
	p.dev_sel = C.ID_AD9361
	p.reference_clk_rate = e200ReferenceHz
	p.two_rx_two_tx_mode_enable = 1
	p.one_rx_one_tx_mode_use_rx_num = 1
	p.one_rx_one_tx_mode_use_tx_num = 1
	p.frequency_division_duplex_mode_enable = 1
	p.frequency_division_duplex_independent_mode_enable = 1

	// The spectrum engine selects the receive fast-lock profiles on
	// CTRL_IN1-3 (REQ-SPE-001): the driver's recall sets the pin select.
	p.rx_fastlock_pincontrol_enable = 1

	// DC offset tracking and the synthesizers' reference, as no-OS's
	// defaults.
	p.dc_offset_tracking_update_event_mask = 5
	p.dc_offset_attenuation_high_range = 6
	p.dc_offset_attenuation_low_range = 5
	p.dc_offset_count_high_range = 0x28
	p.dc_offset_count_low_range = 0x32
	p.trx_synthesizer_target_fref_overwrite_hz = C.MAX_SYNTH_FREF

	// The LOs, the rates and bandwidths, the transmit attenuation.
	p.rx_synthesizer_frequency_hz = e200RxLOHz
	p.tx_synthesizer_frequency_hz = e200TxLOHz
	p.tx_lo_powerdown_managed_enable = 1
	p.rx_path_clock_frequencies = e200RxPathClocks
	p.tx_path_clock_frequencies = e200TxPathClocks
	p.rf_rx_bandwidth_hz = e200RFBandwidthHz
	p.rf_tx_bandwidth_hz = e200RFBandwidthHz
	p.tx_attenuation_mdB = e200TxAttenuation

	// The reference: the TCXO on XTALN, no clock out; the R2's oscillator
	// alike (ARCH-128).
	p.xo_disable_use_ext_refclk_enable = 1
	p.dcxo_coarse_and_fine_tune = [2]C.uint32_t{8, 5920}
	p.clk_output_mode_select = C.CLKOUT_DISABLE

	// Gain control: manual on both channels (REQ-RAD-008; MicroPhase's is
	// the slow attack AGC), the thresholds no-OS's defaults.
	p.gc_adc_large_overload_thresh = 58
	p.gc_adc_ovr_sample_size = 4
	p.gc_adc_small_overload_thresh = 47
	p.gc_dec_pow_measurement_duration = 8192
	p.gc_lmt_overload_high_thresh = 800
	p.gc_lmt_overload_low_thresh = 704
	p.gc_low_power_thresh = 24
	p.gc_max_dig_gain = 15
	p.mgc_dec_gain_step = 2
	p.mgc_inc_gain_step = 2
	agcParameters(&p)

	// RSSI, the auxiliary converters, the temperature sensor, the control
	// outputs.
	p.rssi_delay = 1
	p.rssi_duration = 1000
	p.rssi_restart_mode = 3
	p.rssi_wait = 1
	p.aux_adc_decimation = 256
	p.aux_adc_rate = e200ReferenceHz
	p.aux_dac_manual_mode_enable = 1
	p.temp_sense_decimation = 256
	p.temp_sense_measurement_interval_ms = C.uint16_t(TemperatureInterval.Milliseconds())
	p.temp_sense_offset_signed = -50 // 0xCE
	p.temp_sense_periodic_measurement_enable = 1
	p.ctrl_outs_enable_mask = 0xFF

	// The digital interface: no tuning by the driver (the data port tunes
	// itself); LVDS (ARCH-132), its bias, termination and inversions
	// no-OS's defaults and its delays a start; no port swap
	// (swap_ports_enable 0), as the chip's P1, LVDS's receive port,
	// receives on the pairs named for receiving (ARCH-128).
	p.digital_interface_tune_skip_mode = 2
	p.digital_interface_tune_fir_disable = 1
	p.pp_tx_swap_enable = 1
	p.pp_rx_swap_enable = 1
	p.rx_frame_pulse_mode_enable = 1
	p.lvds_bias_mV = 150
	p.lvds_rx_onchip_termination_enable = 1
	p.lvds_invert1_control = 0xFF
	p.lvds_invert2_control = 0x0F
	p.lvds_mode_enable = 1
	p.rx_data_delay = lvdsRxDataDelay
	p.tx_fb_clock_delay = lvdsTxFBClockDelay
	p.tx_data_delay = lvdsTxDataDelay

	// The transmit monitor, as no-OS's defaults.
	p.low_high_gain_threshold_mdB = 37000
	p.high_gain_dB = 24
	p.tx_mon_delay = 511
	p.tx_mon_duration = 8192
	p.tx1_mon_front_end_gain = 2
	p.tx2_mon_front_end_gain = 2
	p.tx1_mon_lo_cm = 48
	p.tx2_mon_lo_cm = 48

	// The platform: RESETB and the SPI port on the Chip's Bus, through the
	// shim; the other lines not wired.
	p.gpio_resetb.number = C.int32_t(ResetN)
	p.gpio_resetb.platform_ops = &C.shim_gpio_ops
	p.gpio_resetb.extra = unsafe.Pointer(c.extra)
	p.gpio_sync.number = noLine
	p.gpio_cal_sw1.number = noLine
	p.gpio_cal_sw2.number = noLine
	p.spi_param.mode = C.NO_OS_SPI_MODE_1
	p.spi_param.platform_ops = &C.shim_spi_ops
	p.spi_param.extra = unsafe.Pointer(c.extra)
	return p
}

// agcParameters sets the automatic gain control's parameters in p, no-OS's
// defaults; the E200 controls its gain by hand, so they take effect only
// on a channel switched to an AGC.
func agcParameters(p *C.AD9361_InitParam) {
	// The slow attack AGC.
	p.agc_adc_large_overload_exceed_counter = 10
	p.agc_adc_large_overload_inc_steps = 2
	p.agc_adc_small_overload_exceed_counter = 10
	p.agc_dig_gain_step_size = 4
	p.agc_dig_saturation_exceed_counter = 3
	p.agc_gain_update_interval_us = 1000
	p.agc_inner_thresh_high = 10
	p.agc_inner_thresh_high_dec_steps = 1
	p.agc_inner_thresh_low = 12
	p.agc_inner_thresh_low_inc_steps = 1
	p.agc_lmt_overload_large_exceed_counter = 10
	p.agc_lmt_overload_large_inc_steps = 2
	p.agc_lmt_overload_small_exceed_counter = 10
	p.agc_outer_thresh_high = 5
	p.agc_outer_thresh_high_dec_steps = 2
	p.agc_outer_thresh_low = 18
	p.agc_outer_thresh_low_inc_steps = 2
	p.agc_attack_delay_extra_margin_us = 1

	// The fast attack AGC.
	p.fagc_dec_pow_measuremnt_duration = 64
	p.fagc_state_wait_time_ns = 260
	p.fagc_lp_thresh_increment_time = 5
	p.fagc_lp_thresh_increment_steps = 1
	p.fagc_lock_level_lmt_gain_increase_en = 1
	p.fagc_lock_level_gain_increase_upper_limit = 5
	p.fagc_lpf_final_settling_steps = 1
	p.fagc_lmt_final_settling_steps = 1
	p.fagc_final_overrange_count = 3
	p.fagc_use_last_lock_level_for_set_gain_en = 1
	p.fagc_rst_gla_stronger_sig_thresh_exceeded_en = 1
	p.fagc_optimized_gain_offset = 5
	p.fagc_rst_gla_stronger_sig_thresh_above_ll = 10
	p.fagc_rst_gla_engergy_lost_sig_thresh_exceeded_en = 1
	p.fagc_rst_gla_engergy_lost_goto_optim_gain_en = 1
	p.fagc_rst_gla_engergy_lost_sig_thresh_below_ll = 10
	p.fagc_energy_lost_stronger_sig_gain_lock_exit_cnt = 8
	p.fagc_rst_gla_large_adc_overload_en = 1
	p.fagc_rst_gla_large_lmt_overload_en = 1
	p.fagc_power_measurement_duration_in_state5 = 64
	p.fagc_large_overload_inc_steps = 2
}
