package main

import (
	"fmt"
	"time"
)

const (
	ddcAttempts   = 3
	ddcWriteDelay = 50 * time.Millisecond // monitors need time to process a request
	edidSize      = 128
)

type bus interface {
	close()
	write(chip, offset uint32, data []byte) error
	read(chip, offset uint32, n int) ([]byte, error)
}

type display struct {
	index  int    // 1-based
	name   string // EDID model name, or an error placeholder if unreadable
	named  bool   // true if name is a real EDID model name
	serial string // EDID serial number, empty if the monitor reports none
	bus    bus
}

// discoverDisplays lists external displays with their EDID names.
func discoverDisplays(buses []bus) []display {
	displays := make([]display, len(buses))
	for i, b := range buses {
		name, serial, err := readIdentity(b)
		displays[i] = display{index: i + 1, name: name, named: err == nil, serial: serial, bus: b}
	}
	return displays
}

// readIdentity returns the EDID model name and serial; on failure the name is an error placeholder.
func readIdentity(b bus) (name, serial string, err error) {
	edid, err := b.read(edidChip, 0, edidSize)
	if err != nil {
		return fmt.Sprintf("(EDID unreadable: %v)", err), "", err
	}
	name, err = parseEDIDName(edid)
	if err != nil {
		return fmt.Sprintf("(%v)", err), "", err
	}
	serial, err = parseEDIDSerial(edid)
	if err != nil {
		return fmt.Sprintf("(%v)", err), "", err
	}
	return name, serial, nil
}

func (d display) getVCP(code byte) (vcpReading, error) {
	var lastErr error
	for attempt := 0; attempt < ddcAttempts; attempt++ {
		if err := d.bus.write(ddcChip, ddcOffset, buildGetVCP(code)); err != nil {
			lastErr = err
			continue
		}
		time.Sleep(ddcWriteDelay)
		reply, err := d.bus.read(ddcChip, 0, 12)
		if err != nil {
			lastErr = err
			continue
		}
		reading, err := parseGetVCPReply(code, reply)
		if err == nil {
			return reading, nil
		}
		lastErr = err
	}
	return vcpReading{}, fmt.Errorf("display %d (%s): read VCP 0x%02X failed after %d attempts: %w", d.index, d.name, code, ddcAttempts, lastErr)
}

func (d display) setVCP(code byte, value uint16) error {
	var lastErr error
	for attempt := 0; attempt < ddcAttempts; attempt++ {
		lastErr = d.bus.write(ddcChip, ddcOffset, buildSetVCP(code, value))
		if lastErr == nil {
			time.Sleep(ddcWriteDelay)
			return nil
		}
	}
	return fmt.Errorf("display %d (%s): set VCP 0x%02X=%d failed after %d attempts: %w", d.index, d.name, code, value, ddcAttempts, lastErr)
}
