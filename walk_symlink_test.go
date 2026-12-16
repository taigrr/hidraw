package hidraw

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestWalkErrAtSysfsSymlinks(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "class", "hidraw")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	// Real sysfs class entries are links into a separate device tree.
	physical := filepath.Join(base, "devices", "receiver")
	writeTestUevent(t, physical, "HID_ID=0003:0000046D:0000C52B\nHID_NAME=Receiver\n")
	writeTestUevent(t, filepath.Join(physical, "hidraw99"), "HID_NAME=Nested device\n")
	writeTestUevent(t, filepath.Join(root, "unrelated", "hidraw98"), "HID_NAME=Unrelated device\n")

	for _, name := range []string{"hidraw2", "hidraw10", "ignored-link"} {
		target, err := filepath.Rel(root, physical)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("missing-device", filepath.Join(root, "hidraw0")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "hidraw1"), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}

	devices, err := walkErrAt(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("got %d devices: %+v; want only the two readable class links", len(devices), devices)
	}
	// WalkDir ordering is lexical, not numeric. Aliases retain their class names.
	for index, name := range []string{"hidraw10", "hidraw2"} {
		want := parseDevice(physical, name)
		if want.HidName != "Receiver" || want.VendorID != 0x046d || want.DeviceID != 0xc52b {
			t.Fatalf("invalid fixture: %+v", want)
		}
		if !reflect.DeepEqual(devices[index], want) {
			t.Errorf("device %d = %+v, want %+v", index, devices[index], want)
		}
	}
}

func TestWalkErrAtEmptyDirectory(t *testing.T) {
	devices, err := walkErrAt(t.TempDir())
	if err != nil || len(devices) != 0 {
		t.Fatalf("got (%+v, %v), want no devices and no error", devices, err)
	}
}

func TestWalkErrAtPreservesMissingRootError(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing")
	devices, err := walkErrAt(root)
	if devices != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got (%+v, %v), want nil devices and wrapped ErrNotExist", devices, err)
	}
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || pathErr.Path != root {
		t.Fatalf("error %v does not preserve the failing root path", err)
	}
}
