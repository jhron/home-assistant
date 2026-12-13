package main

import (
	"log"

	. "github.com/tbrandon/mbserver"
)

// Simulates a Viessmann HRI/VR unit (Modbus map "Mappa Modbus unità serie HRI-VR ITA Rev.01").
// Behavior notes:
//   - Writes to flows (66, 76) and T-coils (19, 22, 23) are ignored unless coil 18
//     (Attiva tastiera) was written to 1 first — mirrors the real unit's gate.
//   - Coil 35 (reset alarms) clears the simulated global alarm and self-clears.
//   - The simulation starts with an active global alarm so the reset flow can be verified.
type HriVr struct {
	holdings       map[uint16]uint16
	coils          map[uint16]bool
	keyboardActive bool
	globalAlarm    bool
}

func NewHriVr() *HriVr {
	return &HriVr{
		holdings: map[uint16]uint16{
			1:  235,   // T_Mandata 23.5 °C (×10)
			2:  289,   // T_H2O_IN 28.9 °C
			3:  312,   // T_Condensatore 31.2 °C
			4:  158,   // T_Evaporatore 15.8 °C
			25: 50,    // Valore_rinnovo (damper %)
			31: 60,    // HR supply humidity %
			41: 65515, // T_AriaEsterna -2.1 °C (×10, int16 two's complement of -21)
			43: 240,   // SetInverno 24.0 °C
			44: 240,   // SetEstate 24.0 °C
			66: 300,   // PortataAriaTrattata m³/h
			76: 150,   // PortataAriaEstratta m³/h
			89: 55,    // HR_Ambiente %
			90: 228,   // T_Ambiente 22.8 °C
		},
		coils:       map[uint16]bool{},
		globalAlarm: true,
	}
}

func (h *HriVr) Configure(serv *Server) {
	OnReadHoldingRegisters(serv, func(register uint16, numRegs int) ([]uint16, *Exception) {
		values := make([]uint16, numRegs)
		for i := 0; i < numRegs; i++ {
			values[i] = h.holdings[register+uint16(i)]
		}
		return values, &Success
	})
	OnWriteHoldingRegister(serv, func(register uint16, value uint16) *Exception {
		if register != 66 && register != 76 {
			return &IllegalDataAddress
		}
		if !h.keyboardActive {
			log.Printf("IGNORED holding[%d]=%d: keyboard not active (coil 18)\n", register, value)
			return &Success
		}
		h.holdings[register] = value
		log.Printf(">>> CHANGE: holding[%d]=%d\n", register, value)
		return &Success
	})
	OnReadDiscreteInputs(serv, func(address uint16, numInputs int) ([]bool, *Exception) {
		values := make([]bool, numInputs)
		for i := 0; i < numInputs; i++ {
			values[i] = h.readCoil(address + uint16(i))
		}
		return values, &Success
	})
	OnWriteCoil(serv, func(address uint16, value bool) *Exception {
		switch address {
		case 18: // Attiva tastiera
			h.keyboardActive = value
			log.Printf(">>> CHANGE: keyboardActive=%v\n", value)
		case 19, 22, 23: // DeumidificazioneT, RinnovoT, StagioneT
			if !h.keyboardActive {
				log.Printf("IGNORED coil[%d]=%v: keyboard not active (coil 18)\n", address, value)
				return &Success
			}
			h.coils[address] = value
			log.Printf(">>> CHANGE: coil[%d]=%v\n", address, value)
		case 35: // Reset allarms — clears alarm, self-clears
			if value {
				h.globalAlarm = false
				log.Printf(">>> CHANGE: alarms reset\n")
			}
		default:
			return &IllegalDataAddress
		}
		return &Success
	})
}

// readCoil derives status coils from the requested states.
func (h *HriVr) readCoil(address uint16) bool {
	switch address {
	case 1: // Deumidificazione (state) follows the request
		return h.coils[19]
	case 4: // Rinnovo (state) follows the request
		return h.coils[22]
	case 5: // Stagione (state) follows StagioneT
		return h.coils[23]
	case 8: // compressor runs while dehumidifying
		return h.coils[19]
	case 9: // supply fan runs when anything is active
		return h.coils[19] || h.coils[22]
	case 10: // extract fan runs during renewal
		return h.coils[22]
	case 18:
		return h.keyboardActive
	case 34: // global alarm
		return h.globalAlarm
	case 35: // reset coil self-clears
		return false
	case 56: // F7 filter clean
		return false
	default:
		return h.coils[address]
	}
}
