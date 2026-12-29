package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// DDC/CI constants (VESA MCCS).
const (
	ddcChip   = 0x37 // DDC/CI I2C address
	ddcOffset = 0x51 // host source address, used as I2C data offset
	edidChip  = 0x50

	vcpBrightness = 0x10
	vcpInput      = 0x60
	vcpVolume     = 0x62
	vcpPower      = 0xD6

	powerOn      = 0x01
	powerStandby = 0x04
	powerOff     = 0x05 // hard off: many monitors stop answering DDC until the power button is pressed

	opGetVCP      = 0x01
	opGetVCPReply = 0x02
	opSetVCP      = 0x03

	ddcWriteSeed = 0x6E ^ ddcOffset // destination address ^ source address
	ddcReplySeed = 0x50             // host address, seed of reply checksums
)

// builtinInputs maps MCCS standard input source values to names.
var builtinInputs = map[string]uint16{
	"dp1":   0x0F,
	"dp2":   0x10,
	"hdmi1": 0x11,
	"hdmi2": 0x12,
}

var errReplyInvalid = errors.New("invalid DDC reply")

type vcpReading struct {
	Current uint16
	Max     uint16
}

func checksum(seed byte, data []byte) byte {
	sum := seed
	for _, b := range data {
		sum ^= b
	}
	return sum
}

func withChecksum(frame []byte) []byte {
	return append(frame, checksum(ddcWriteSeed, frame))
}

func buildSetVCP(code byte, value uint16) []byte {
	return withChecksum([]byte{0x84, opSetVCP, code, byte(value >> 8), byte(value)})
}

func buildGetVCP(code byte) []byte {
	return withChecksum([]byte{0x82, opGetVCP, code})
}

// parseGetVCPReply decodes the reply to a Get VCP request.
// Layout: 6E 88 02 rc code type maxH maxL curH curL chk
func parseGetVCPReply(code byte, reply []byte) (vcpReading, error) {
	const replyLen = 11
	if len(reply) < replyLen {
		return vcpReading{}, fmt.Errorf("%w: got %d bytes, want %d: % X", errReplyInvalid, len(reply), replyLen, reply)
	}
	r := reply[:replyLen]
	if r[2] != opGetVCPReply {
		return vcpReading{}, fmt.Errorf("%w: unexpected opcode 0x%02X: % X", errReplyInvalid, r[2], r)
	}
	if want := checksum(ddcReplySeed, r[:replyLen-1]); r[replyLen-1] != want {
		return vcpReading{}, fmt.Errorf("%w: checksum 0x%02X, want 0x%02X: % X", errReplyInvalid, r[replyLen-1], want, r)
	}
	if r[3] != 0 {
		return vcpReading{}, fmt.Errorf("monitor does not support VCP 0x%02X (result code 0x%02X)", code, r[3])
	}
	if r[4] != code {
		return vcpReading{}, fmt.Errorf("%w: reply is for VCP 0x%02X, asked 0x%02X", errReplyInvalid, r[4], code)
	}
	return vcpReading{
		Max:     uint16(r[6])<<8 | uint16(r[7]),
		Current: uint16(r[8])<<8 | uint16(r[9]),
	}, nil
}

// edidText returns the text of the 18-byte descriptor with the given tag (0xFC name, 0xFF serial).
func edidText(edid []byte, tag byte) (string, bool, error) {
	if len(edid) < 128 {
		return "", false, fmt.Errorf("EDID too short: %d bytes", len(edid))
	}
	for off := 54; off+18 <= 126; off += 18 {
		desc := edid[off : off+18]
		if desc[0] == 0 && desc[1] == 0 && desc[2] == 0 && desc[3] == tag {
			return strings.TrimSpace(strings.TrimRight(string(desc[5:18]), "\n\x00")), true, nil
		}
	}
	return "", false, nil
}

// parseEDIDName extracts the monitor name descriptor (tag 0xFC).
func parseEDIDName(edid []byte) (string, error) {
	name, found, err := edidText(edid, 0xFC)
	if err != nil {
		return "", err
	}
	if !found {
		return "", errors.New("EDID has no monitor name descriptor")
	}
	return name, nil
}

// parseEDIDSerial extracts the serial number descriptor (tag 0xFF); empty if the monitor has none.
func parseEDIDSerial(edid []byte) (string, error) {
	serial, _, err := edidText(edid, 0xFF)
	return serial, err
}

// parseInput accepts an alias or a numeric VCP value (decimal or 0x..).
func parseInput(s string, aliases map[string]uint16) (uint16, error) {
	if v, ok := aliases[strings.ToLower(s)]; ok {
		return v, nil
	}
	v, err := strconv.ParseUint(s, 0, 16)
	if err != nil {
		return 0, fmt.Errorf("unknown input %q: use an alias (see \"yaddc input list\") or a number (e.g. 25 or 0x19)", s)
	}
	return uint16(v), nil
}

// levelControls maps continuous VCP controls (0..max) to their CLI names.
var levelControls = map[string]byte{
	"brightness": vcpBrightness,
	"volume":     vcpVolume,
}

// parseLevel parses a value for a continuous control and checks it against the monitor's maximum.
func parseLevel(s string, max uint16) (uint16, error) {
	v, err := strconv.ParseUint(s, 10, 16)
	if err != nil || v > uint64(max) {
		return 0, fmt.Errorf("invalid level %q: use a whole number from 0 to %d", s, max)
	}
	return uint16(v), nil
}

// parseOffMode maps the arguments after "off" to a power state: none = standby, "hard" = full off.
func parseOffMode(args []string) (uint16, error) {
	switch {
	case len(args) == 0:
		return powerStandby, nil
	case len(args) == 1 && args[0] == "hard":
		return powerOff, nil
	}
	return 0, fmt.Errorf("unknown off mode %q: use \"off\" for standby or \"off hard\"", strings.Join(args, " "))
}
