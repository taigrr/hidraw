package usbid

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const testDB = `# Test USB IDs
0001  Test Vendor
	0001  Test Device One
		00  Test Interface
	0002  Test Device Two
0002  Another Vendor
	abcd  Some Device
`

func TestParse(t *testing.T) {
	vendors, err := Parse(strings.NewReader(testDB))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	if len(vendors) != 2 {
		t.Fatalf("expected 2 vendors, got %d", len(vendors))
	}

	v1 := vendors[ID(0x0001)]
	if v1.Name != "Test Vendor" {
		t.Errorf("vendor 0001 name = %q, want %q", v1.Name, "Test Vendor")
	}
	if len(v1.Devices) != 2 {
		t.Fatalf("vendor 0001: expected 2 devices, got %d", len(v1.Devices))
	}

	d1 := v1.Devices[ID(0x0001)]
	if d1.Name != "Test Device One" {
		t.Errorf("device 0001:0001 name = %q, want %q", d1.Name, "Test Device One")
	}
	if len(d1.Interfaces) != 1 {
		t.Fatalf("device 0001:0001: expected 1 interface, got %d", len(d1.Interfaces))
	}
	iface := d1.Interfaces[ID(0x00)]
	if iface.Name != "Test Interface" {
		t.Errorf("interface name = %q, want %q", iface.Name, "Test Interface")
	}

	d2 := v1.Devices[ID(0x0002)]
	if d2.Name != "Test Device Two" {
		t.Errorf("device 0001:0002 name = %q, want %q", d2.Name, "Test Device Two")
	}

	v2 := vendors[ID(0x0002)]
	if v2.Name != "Another Vendor" {
		t.Errorf("vendor 0002 name = %q, want %q", v2.Name, "Another Vendor")
	}
}

func TestParseEmpty(t *testing.T) {
	vendors, err := Parse(strings.NewReader(""))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(vendors) != 0 {
		t.Errorf("expected 0 vendors, got %d", len(vendors))
	}
}

func TestParseCommentsOnly(t *testing.T) {
	input := "# This is a comment\n# Another comment\n"
	vendors, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(vendors) != 0 {
		t.Errorf("expected 0 vendors, got %d", len(vendors))
	}
}

func TestParseDoesNotAttachClassDevicesToPreviousVendor(t *testing.T) {
	input := `0001  Test Vendor
	0001  Test Device
C 00  Device
	03  Human Interface Device
0002  Another Vendor
	0002  Another Device
`

	vendors, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	vendor := vendors[ID(0x0001)]
	if _, ok := vendor.Devices[ID(0x03)]; ok {
		t.Fatal("class entry 03 was parsed as a device under vendor 0001")
	}
	if _, ok := vendors[ID(0x0002)]; !ok {
		t.Fatal("vendor 0002 was not parsed after class section")
	}
}

func TestParseDoesNotAttachInterfaceAfterMalformedDevice(t *testing.T) {
	input := `0001  Test Vendor
	0001  Test Device
	bad   Malformed Device
		02  Wrong Interface
	0002  Next Device
		03  Right Interface
`

	vendors, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	vendor, ok := vendors[ID(0x0001)]
	if !ok {
		t.Fatal("vendor 0001 was not parsed")
	}

	firstDevice, ok := vendor.Devices[ID(0x0001)]
	if !ok || firstDevice.Name != "Test Device" {
		t.Fatalf("device 0001 was not parsed correctly: %+v (ok=%v)", firstDevice, ok)
	}
	if _, ok := firstDevice.Interfaces[ID(0x02)]; ok {
		t.Fatal("interface after malformed device was attached to the previous valid device")
	}

	nextDevice, ok := vendor.Devices[ID(0x0002)]
	if !ok || nextDevice.Name != "Next Device" {
		t.Fatalf("device 0002 was not parsed correctly: %+v (ok=%v)", nextDevice, ok)
	}
	if _, ok := nextDevice.Interfaces[ID(0x03)]; !ok {
		t.Fatal("interface after valid device was not parsed")
	}
}

func TestParseDoesNotAttachInterfaceAfterTooShortDeviceLine(t *testing.T) {
	input := `0001  Test Vendor
	0001  Test Device
	x
		02  Wrong Interface
	0002  Next Device
		03  Right Interface
`

	vendors, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	vendor, ok := vendors[ID(0x0001)]
	if !ok {
		t.Fatal("vendor 0001 was not parsed")
	}

	firstDevice := vendor.Devices[ID(0x0001)]
	if _, ok := firstDevice.Interfaces[ID(0x02)]; ok {
		t.Fatal("interface after too-short device line was attached to the previous valid device")
	}

	nextDevice, ok := vendor.Devices[ID(0x0002)]
	if !ok || nextDevice.Name != "Next Device" {
		t.Fatalf("device 0002 was not parsed correctly: %+v (ok=%v)", nextDevice, ok)
	}
	if _, ok := nextDevice.Interfaces[ID(0x03)]; !ok {
		t.Fatal("interface after valid device was not parsed")
	}
}

func TestParseDoesNotAttachDeviceAfterMalformedVendorLine(t *testing.T) {
	input := `0001  Test Vendor
	0001  Test Device
x
	0002  Ghost Device
0003  Next Vendor
	0004  Real Device
`

	vendors, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	firstVendor, ok := vendors[ID(0x0001)]
	if !ok {
		t.Fatal("vendor 0001 was not parsed")
	}
	if _, ok := firstVendor.Devices[ID(0x0002)]; ok {
		t.Fatal("device after too-short vendor line was attached to the previous valid vendor")
	}

	nextVendor, ok := vendors[ID(0x0003)]
	if !ok || nextVendor.Name != "Next Vendor" {
		t.Fatalf("vendor 0003 was not parsed correctly: %+v (ok=%v)", nextVendor, ok)
	}
	if _, ok := nextVendor.Devices[ID(0x0004)]; !ok {
		t.Fatal("device after valid vendor was not parsed")
	}
}

func TestParseEmbeddedIDs(t *testing.T) {
	// Verify that the embedded DB was parsed successfully at init.
	if Vendors == nil {
		t.Fatal("Vendors is nil after init")
	}
	if len(Vendors) < 100 {
		t.Errorf("expected at least 100 vendors from embedded DB, got %d", len(Vendors))
	}

	// Spot check a well-known vendor.
	logitech := Vendors[ID(0x046d)]
	if logitech.Name == "" {
		t.Error("expected Logitech (046d) to be present in embedded DB")
	}
}

func TestLoadDBReplacesVendors(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "usb.ids")
	const customDB = `1234  Custom Vendor
	5678  Custom Device
`
	if err := os.WriteFile(dbPath, []byte(customDB), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	original := Vendors
	t.Cleanup(func() {
		Vendors = original
	})

	vendors, err := loadDB(dbPath)
	if err != nil {
		t.Fatalf("loadDB() error = %v", err)
	}
	if len(vendors) != 1 {
		t.Fatalf("len(vendors) = %d, want 1", len(vendors))
	}
	if Vendors[ID(0x1234)].Name != "Custom Vendor" {
		t.Fatalf("loaded vendor name = %q, want %q", Vendors[ID(0x1234)].Name, "Custom Vendor")
	}
	if LookupDevice(ID(0x1234), ID(0x5678)) != "Custom Device" {
		t.Fatalf("LookupDevice() = %q, want %q", LookupDevice(ID(0x1234), ID(0x5678)), "Custom Device")
	}
}

func TestLoadDBReturnsErrorForMissingFile(t *testing.T) {
	original := Vendors
	originalLogitech := LookupVendor(ID(0x046d))
	t.Cleanup(func() {
		Vendors = original
	})

	if _, err := loadDB(filepath.Join(t.TempDir(), "missing.ids")); err == nil {
		t.Fatal("loadDB() error = nil, want error")
	}
	if LookupVendor(ID(0x046d)) != originalLogitech {
		t.Fatal("Vendors changed after loadDB() error")
	}
}

func TestParseRejectsMissingIDSeparators(t *testing.T) {
	for _, test := range []struct {
		name      string
		malformed string
	}{
		{"vendor", "0002Wrong Vendor\n\t0002  Wrong Device\n\t\t02  Wrong Interface\n"},
		{"device", "\t0002Wrong Device\n\t\t02  Wrong Interface\n"},
		{"interface", "\t\t02Wrong Interface\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := "0001  Vendor\n\t0001  Device\n\t\t00  Interface\n" + test.malformed +
				"0003\tNext Vendor\n\t0004\tNext Device\n\t\t01\tNext Interface\n"
			vendors, err := Parse(strings.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			if len(vendors) != 2 {
				t.Errorf("got %d vendors, want 2", len(vendors))
			}
			vendor := vendors[ID(1)]
			if vendor.Name != "Vendor" || len(vendor.Devices) != 1 {
				t.Errorf("valid vendor changed: %+v", vendor)
			}
			device := vendor.Devices[ID(1)]
			if device.Name != "Device" || len(device.Interfaces) != 1 || device.Interfaces[ID(0)].Name != "Interface" {
				t.Errorf("valid device changed: %+v", device)
			}
			if got := vendors[ID(3)].Devices[ID(4)].Interfaces[ID(1)].Name; got != "Next Interface" {
				t.Errorf("valid tab-separated hierarchy did not recover: %q", got)
			}
		})
	}
}

// A reader may return valid bytes and an error in the same Read call.
type failingDBReader struct {
	contents string
	err      error
}

func (reader *failingDBReader) Read(buffer []byte) (int, error) {
	count := copy(buffer, reader.contents)
	reader.contents = reader.contents[count:]
	if len(reader.contents) == 0 {
		return count, reader.err
	}
	return count, nil
}

func TestParseReadFailureDiscardsPartialDatabase(t *testing.T) {
	readErr := errors.New("database read failed")
	for _, contents := range []string{"", testDB, strings.TrimSuffix(testDB, "\n")} {
		t.Run(fmt.Sprintf("bytes_%d", len(contents)), func(t *testing.T) {
			vendors, err := Parse(&failingDBReader{contents: contents, err: readErr})
			if !errors.Is(err, readErr) {
				t.Fatalf("Parse error = %v, want wrapped read error", err)
			}
			if !strings.Contains(err.Error(), "scanning usb.ids") {
				t.Errorf("Parse error lacks operation context: %v", err)
			}
			if vendors != nil {
				t.Fatalf("Parse returned partial database after read failure: %#v", vendors)
			}
		})
	}
}

func TestParseDataWithEOF(t *testing.T) {
	contents := strings.TrimSuffix(testDB, "\n")
	want, err := Parse(strings.NewReader(contents))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(&failingDBReader{contents: contents, err: io.EOF})
	if err != nil {
		t.Fatalf("Parse returned error with final data and EOF: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse lost data returned with EOF: got %#v, want %#v", got, want)
	}
}

func TestLoadDBParseFailurePreservesDatabase(t *testing.T) {
	original := Vendors
	t.Cleanup(func() { Vendors = original })
	const vendorID ID = 0x1234
	const deviceID ID = 0x5678
	Vendors = map[ID]Vendor{
		vendorID: {Name: "Retained Vendor", Devices: map[ID]Device{
			deviceID: {Name: "Retained Device", Interfaces: map[ID]Interface{
				0: {Name: "Retained Interface"},
			}},
		}},
	}
	retained := Vendors
	path := filepath.Join(t.TempDir(), "invalid.ids")
	// A valid prefix ensures this exercises partial parsing, not just empty input.
	contents := testDB + "ffff  " + strings.Repeat("x", bufio.MaxScanTokenSize) + "\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	vendors, err := loadDB(path)
	if !errors.Is(err, bufio.ErrTooLong) {
		t.Fatalf("loadDB error = %v, want wrapped scanner token error", err)
	}
	if vendors != nil {
		t.Fatalf("loadDB returned partial database: %#v", vendors)
	}
	if !reflect.DeepEqual(Vendors, retained) {
		t.Fatalf("failed reload changed database: got %#v, want %#v", Vendors, retained)
	}
	if LookupDevice(vendorID, deviceID) != "Retained Device" {
		t.Fatal("failed reload changed device lookup")
	}
}
