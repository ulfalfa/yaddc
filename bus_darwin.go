package main

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <IOKit/IOKitLib.h>
#include <CoreFoundation/CoreFoundation.h>
#include <string.h>

// Private IOKit API (Apple Silicon), same one m1ddc uses.
typedef CFTypeRef IOAVServiceRef;
extern IOAVServiceRef IOAVServiceCreateWithService(CFAllocatorRef allocator, io_service_t service);
extern IOReturn IOAVServiceReadI2C(IOAVServiceRef service, uint32_t chipAddress, uint32_t offset, void *outputBuffer, uint32_t outputBufferSize);
extern IOReturn IOAVServiceWriteI2C(IOAVServiceRef service, uint32_t chipAddress, uint32_t dataAddress, void *inputBuffer, uint32_t inputBufferSize);

// Collects AV services of external displays. Returns the count, or -1 if the registry cannot be walked.
// The caller owns the returned services and releases them with releaseService.
static int externalServices(IOAVServiceRef *out, int max) {
	io_registry_entry_t root = IORegistryGetRootEntry(kIOMainPortDefault);
	io_iterator_t it;
	if (IORegistryEntryCreateIterator(root, "IOService", kIORegistryIterateRecursively, &it) != KERN_SUCCESS) {
		return -1;
	}
	int n = 0;
	io_service_t entry;
	while (n < max && (entry = IOIteratorNext(it))) {
		io_name_t name;
		if (IORegistryEntryGetName(entry, name) == KERN_SUCCESS && strcmp(name, "DCPAVServiceProxy") == 0) {
			CFTypeRef loc = IORegistryEntrySearchCFProperty(entry, kIOServicePlane, CFSTR("Location"), kCFAllocatorDefault, kIORegistryIterateRecursively);
			int external = loc && CFGetTypeID(loc) == CFStringGetTypeID() && CFStringCompare(loc, CFSTR("External"), 0) == kCFCompareEqualTo;
			if (loc) CFRelease(loc);
			if (external) {
				IOAVServiceRef svc = IOAVServiceCreateWithService(kCFAllocatorDefault, entry);
				if (svc) out[n++] = svc;
			}
		}
		IOObjectRelease(entry);
	}
	IOObjectRelease(it);
	IOObjectRelease(root);
	return n;
}
static void releaseService(IOAVServiceRef svc) { CFRelease(svc); }
*/
import "C"

import (
	"fmt"
	"unsafe"
)

const maxDisplays = 8

// avBus talks I2C to one display through IOAVService.
type avBus struct {
	service C.IOAVServiceRef
}

func (b avBus) close() { C.releaseService(b.service) }

func closeBuses(buses []bus) {
	for _, b := range buses {
		b.close()
	}
}

func (b avBus) write(chip, offset uint32, data []byte) error {
	rc := C.IOAVServiceWriteI2C(b.service, C.uint32_t(chip), C.uint32_t(offset), unsafe.Pointer(&data[0]), C.uint32_t(len(data)))
	if rc != 0 {
		return fmt.Errorf("I2C write to 0x%02X failed (IOReturn 0x%X): check that the cable is connected and the monitor is awake", chip, uint32(rc))
	}
	return nil
}

func (b avBus) read(chip, offset uint32, n int) ([]byte, error) {
	buf := make([]byte, n)
	rc := C.IOAVServiceReadI2C(b.service, C.uint32_t(chip), C.uint32_t(offset), unsafe.Pointer(&buf[0]), C.uint32_t(n))
	if rc != 0 {
		return nil, fmt.Errorf("I2C read from 0x%02X failed (IOReturn 0x%X): check that the cable is connected and the monitor is awake", chip, uint32(rc))
	}
	return buf, nil
}

// openBuses returns one bus per external display, in registry order.
func openBuses() ([]bus, error) {
	var services [maxDisplays]C.IOAVServiceRef
	n := int(C.externalServices(&services[0], maxDisplays))
	if n < 0 {
		return nil, fmt.Errorf("cannot enumerate IORegistry: run on macOS with Apple Silicon")
	}
	buses := make([]bus, n)
	for i := 0; i < n; i++ {
		buses[i] = avBus{service: services[i]}
	}
	return buses, nil
}
