package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	. "github.com/tbrandon/mbserver"
)

const hriVrDefinition = "../../addon/rootfs/usr/src/app/src/features/hru/definitions/units/viessmann-hri-vr.json"

type modbusCall struct {
	function string
	address  uint16
}

// collectModbusCalls walks the definition's scripts and returns every Modbus call with its address.
func collectModbusCalls(node any, calls *[]modbusCall) {
	switch value := node.(type) {
	case map[string]any:
		if fn, ok := value["function"].(string); ok {
			if args, ok := value["args"].([]any); ok && len(args) > 0 {
				if address, ok := args[0].(float64); ok && len(fn) > 7 && fn[:7] == "modbus_" {
					*calls = append(*calls, modbusCall{fn, uint16(address)})
				}
			}
		}
		for _, child := range value {
			collectModbusCalls(child, calls)
		}
	case []any:
		for _, child := range value {
			collectModbusCalls(child, calls)
		}
	}
}

func loadDefinitionCalls(t *testing.T) []modbusCall {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(hriVrDefinition))
	if err != nil {
		t.Fatalf("read definition: %v", err)
	}
	var definition map[string]any
	if err := json.Unmarshal(raw, &definition); err != nil {
		t.Fatalf("parse definition: %v", err)
	}
	var calls []modbusCall
	collectModbusCalls(definition["integration"], &calls)
	if len(calls) == 0 {
		t.Fatal("no Modbus calls found in the definition")
	}
	return calls
}

func TestHriVrServesEveryAddressOfTheDefinition(t *testing.T) {
	h := NewHriVr()
	for _, call := range loadDefinitionCalls(t) {
		switch call.function {
		case "modbus_read_holding":
			if _, ex := h.readHoldings(call.address, 1); *ex != Success {
				t.Errorf("read holding %d: %v", call.address, *ex)
			}
		case "modbus_write_holding":
			current, ex := h.readHoldings(call.address, 1)
			if *ex != Success {
				t.Fatalf("read holding %d before write: %v", call.address, *ex)
			}
			if ex := h.writeHolding(call.address, current[0]); *ex != Success {
				t.Errorf("write holding %d: %v", call.address, *ex)
			}
		case "modbus_read_discrete":
			if _, ex := h.readDiscrete(call.address, 1); *ex != Success {
				t.Errorf("read discrete %d: %v", call.address, *ex)
			}
		case "modbus_write_coil":
			if ex := h.writeCoil(call.address, true); *ex != Success {
				t.Errorf("write coil %d: %v", call.address, *ex)
			}
			if state, _ := h.readDiscrete(call.address, 1); !state[0] {
				t.Errorf("discrete %d does not follow coil write", call.address)
			}
		default:
			t.Errorf("unexpected Modbus function %s", call.function)
		}
	}
}

func TestHriVrStartsAtCasaIvreaOperatingValues(t *testing.T) {
	h := NewHriVr()
	values, ex := h.readHoldings(11, 1)
	if *ex != Success || values[0] != 150 {
		t.Errorf("power holding 11 = %v (%v), want 150", values, *ex)
	}
	values, _ = h.readHoldings(15, 1)
	if values[0] != 110 {
		t.Errorf("extract flow holding 15 = %d, want 110", values[0])
	}
	values, _ = h.readHoldings(22, 1)
	if values[0] != 600 {
		t.Errorf("humidity target holding 22 = %d, want 600 (60 %% x10)", values[0])
	}
}

func TestHriVrHoldingsEndAt39(t *testing.T) {
	h := NewHriVr()
	if _, ex := h.readHoldings(40, 1); *ex != IllegalDataAddress {
		t.Errorf("read holding 40: %v, want IllegalDataAddress", *ex)
	}
	if _, ex := h.readHoldings(38, 3); *ex != IllegalDataAddress {
		t.Errorf("read holdings 38-40: %v, want IllegalDataAddress", *ex)
	}
}

func TestHriVrRejectsPowerBelow150(t *testing.T) {
	h := NewHriVr()
	if ex := h.writeHolding(11, 140); *ex != IllegalDataValue {
		t.Errorf("write power 140: %v, want IllegalDataValue", *ex)
	}
	values, _ := h.readHoldings(11, 1)
	if values[0] != 150 {
		t.Errorf("power after rejected write = %d, want 150", values[0])
	}
	if ex := h.writeHolding(11, 200); *ex != Success {
		t.Errorf("write power 200: %v", *ex)
	}
	values, _ = h.readHoldings(11, 1)
	if values[0] != 200 {
		t.Errorf("power after write = %d, want 200", values[0])
	}
}

func TestHriVrHasNoKeyboardGate(t *testing.T) {
	h := NewHriVr()
	if ex := h.writeCoil(18, true); *ex != IllegalDataAddress {
		t.Errorf("write coil 18: %v, want IllegalDataAddress (no BMS gate on SW 2.2)", *ex)
	}
	if ex := h.writeHolding(15, 150); *ex != Success {
		t.Errorf("write extract flow without any gate: %v", *ex)
	}
}
