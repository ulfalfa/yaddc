package main

import (
	"bytes"
	"errors"
	"testing"
)

func TestBuildSetVCP(t *testing.T) {
	got := buildSetVCP(vcpInput, 0x0011)
	want := []byte{0x84, 0x03, 0x60, 0x00, 0x11, 0x6E ^ 0x51 ^ 0x84 ^ 0x03 ^ 0x60 ^ 0x11}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % X, want % X", got, want)
	}
}

func TestBuildGetVCP(t *testing.T) {
	got := buildGetVCP(vcpPower)
	want := []byte{0x82, 0x01, 0xD6, 0x6E ^ 0x51 ^ 0x82 ^ 0x01 ^ 0xD6}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % X, want % X", got, want)
	}
}

func reply(code byte, rc byte, max, cur uint16) []byte {
	r := []byte{0x6E, 0x88, 0x02, rc, code, 0x00, byte(max >> 8), byte(max), byte(cur >> 8), byte(cur)}
	return append(r, checksum(ddcReplySeed, r))
}

func TestParseGetVCPReply(t *testing.T) {
	got, err := parseGetVCPReply(vcpInput, reply(vcpInput, 0, 0x1B, 0x0F))
	if err != nil {
		t.Fatal(err)
	}
	if got.Current != 0x0F || got.Max != 0x1B {
		t.Fatalf("got %+v", got)
	}
}

func TestParseGetVCPReplyErrors(t *testing.T) {
	bad := reply(vcpInput, 0, 0x1B, 0x0F)
	bad[10] ^= 0xFF
	cases := map[string][]byte{
		"short":     {0x6E, 0x88},
		"checksum":  bad,
		"wrong vcp": reply(vcpPower, 0, 1, 1),
	}
	for name, r := range cases {
		if _, err := parseGetVCPReply(vcpInput, r); !errors.Is(err, errReplyInvalid) {
			t.Errorf("%s: got %v, want errReplyInvalid", name, err)
		}
	}
	if _, err := parseGetVCPReply(vcpInput, reply(vcpInput, 1, 0, 0)); err == nil {
		t.Error("unsupported VCP: want error")
	}
}

func TestParseEDIDName(t *testing.T) {
	edid := make([]byte, 128)
	copy(edid[72:], []byte{0, 0, 0, 0xFC, 0})
	copy(edid[77:], "DELL U4025QW\n")
	got, err := parseEDIDName(edid)
	if err != nil || got != "DELL U4025QW" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := parseEDIDName(make([]byte, 128)); err == nil {
		t.Error("no descriptor: want error")
	}
	copy(edid[90:], []byte{0, 0, 0, 0xFF, 0})
	copy(edid[95:], "ABC123\n")
	if serial, err := parseEDIDSerial(edid); err != nil || serial != "ABC123" {
		t.Errorf("serial: %q, %v", serial, err)
	}
	if serial, err := parseEDIDSerial(make([]byte, 128)); err != nil || serial != "" {
		t.Errorf("no serial: %q, %v", serial, err)
	}
}

func TestParseInput(t *testing.T) {
	for in, want := range map[string]uint16{"hdmi1": 0x11, "DP2": 0x10, "25": 25, "0x19": 25} {
		got, err := parseInput(in, builtinInputs)
		if err != nil || got != want {
			t.Errorf("%s: got %d, %v; want %d", in, got, err, want)
		}
	}
	if _, err := parseInput("foo", builtinInputs); err == nil {
		t.Error("foo: want error")
	}
}

func TestParseLevel(t *testing.T) {
	if v, err := parseLevel("40", 100); err != nil || v != 40 {
		t.Errorf("got %d, %v", v, err)
	}
	for _, in := range []string{"101", "-1", "abc", "", "get", "set"} {
		if _, err := parseLevel(in, 100); err == nil {
			t.Errorf("%q: want error", in)
		}
	}
}

func TestParseOffMode(t *testing.T) {
	if v, err := parseOffMode(nil); err != nil || v != powerStandby {
		t.Errorf("standby: %d, %v", v, err)
	}
	if v, err := parseOffMode([]string{"hard"}); err != nil || v != powerOff {
		t.Errorf("hard: %d, %v", v, err)
	}
	if _, err := parseOffMode([]string{"soft"}); err == nil {
		t.Error("soft: want error")
	}
}
