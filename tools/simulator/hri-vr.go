package main

import (
	"log"

	. "github.com/tbrandon/mbserver"
)

// Simulates a Viessmann HRI/VR unit (Under-tree VR300S, application SW 2.2) with the register map
// calibrated on the real unit in Casa Ivrea (2026-08-10/11), the map viessmann-hri-vr.json uses:
//   - holding registers 0-39 only; a read past 39 fails with IllegalDataAddress
//   - holding 11 supply flow in m³/h (the unit refuses less than 150), 15 bath extraction flow,
//     22 humidity target (×10); temperatures ×10 as int16: 1 room (wall terminal), 3 supply,
//     4 water inlet, 36 outside; 2 room humidity (×10)
//   - coils 1 dehumidify, 4 renewal, 5 season (summer), 10 automatic mode; their state reads back
//     as discrete inputs at the same addresses
//   - discrete input 34 global alarm, 56 dirty filter
//   - no BMS gate (coil 18) and no watchdog on SW 2.2
//
// The start values are the unit's operating values in Casa Ivrea on 2026-12-13.
type HriVr struct {
	holdings map[uint16]uint16
	coils    map[uint16]bool
}

const hriVrLastHolding = 39

var hriVrWritableCoils = map[uint16]string{1: "dehumidify", 4: "renewal", 5: "season", 10: "automaticMode"}

func NewHriVr() *HriVr {
	return &HriVr{
		holdings: map[uint16]uint16{
			1:  155, // room temperature 15.5 °C (wall terminal)
			2:  599, // room humidity 59.9 %
			3:  199, // supply temperature 19.9 °C
			4:  260, // water inlet 26.0 °C
			11: 150, // supply flow (power) m³/h
			15: 110, // bath extraction flow m³/h
			22: 600, // humidity target 60.0 %
			36: 145, // outside temperature 14.5 °C
		},
		coils: map[uint16]bool{},
	}
}

func (h *HriVr) Configure(serv *Server) {
	OnReadHoldingRegisters(serv, h.readHoldings)
	OnWriteHoldingRegister(serv, h.writeHolding)
	OnReadDiscreteInputs(serv, h.readDiscrete)
	OnWriteCoil(serv, h.writeCoil)
}

func (h *HriVr) readHoldings(register uint16, numRegs int) ([]uint16, *Exception) {
	if numRegs < 1 || int(register)+numRegs-1 > hriVrLastHolding {
		return []uint16{}, &IllegalDataAddress
	}
	values := make([]uint16, numRegs)
	for i := range values {
		values[i] = h.holdings[register+uint16(i)]
	}
	return values, &Success
}

func (h *HriVr) writeHolding(register uint16, value uint16) *Exception {
	switch register {
	case 11:
		if value < 150 {
			log.Printf("REJECTED holding[11]=%d: the unit refuses a supply flow below 150 m³/h\n", value)
			return &IllegalDataValue
		}
	case 15, 22:
	default:
		return &IllegalDataAddress
	}
	h.holdings[register] = value
	log.Printf(">>> CHANGE: holding[%d]=%d\n", register, value)
	return &Success
}

func (h *HriVr) readDiscrete(address uint16, numInputs int) ([]bool, *Exception) {
	values := make([]bool, numInputs)
	for i := range values {
		values[i] = h.coils[address+uint16(i)]
	}
	return values, &Success
}

func (h *HriVr) writeCoil(address uint16, value bool) *Exception {
	name, ok := hriVrWritableCoils[address]
	if !ok {
		return &IllegalDataAddress
	}
	h.coils[address] = value
	log.Printf(">>> CHANGE: coil[%d] %s=%v\n", address, name, value)
	return &Success
}
