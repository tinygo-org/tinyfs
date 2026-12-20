//go:build !tinygo

package fatfs

import "testing"

// checkMkfs formats a device and checks the cluster count against the FAT
// type in the MBR. It reports whether Format succeeded.
func checkMkfs(t *testing.T, sectors int64) bool {
	t.Helper()
	dev := newSparseDevice(t, sectors)
	fs := New(dev).Configure(&Config{SectorSize: 512})
	if err := fs.Format(); err != nil {
		return false
	}
	v := readVolume(dev)
	switch v.sysID {
	case 0x01: // FAT12
		if v.clusters > 4084 {
			t.Errorf("%d sectors: FAT12 with %d clusters, want at most 4084", sectors, v.clusters)
		}
	case 0x04, 0x06: // FAT16, 4085 is valid but f_mount reads it as FAT12 (MAX_FAT12)
		if v.clusters < 4086 || v.clusters > 65524 {
			t.Errorf("%d sectors: FAT16 with %d clusters, want 4086 to 65524", sectors, v.clusters)
		}
	default:
		t.Errorf("%d sectors: unexpected MBR system ID 0x%02X", sectors, v.sysID)
	}
	if err := fs.Mount(); err != nil {
		t.Errorf("%d sectors: mount after format: %v", sectors, err)
	}
	return true
}

// TestFormatFATTypeLimits covers the sizes where f_mkfs wrote FAT16 with 65525
// clusters, and the FAT12/FAT16 boundary.
func TestFormatFATTypeLimits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sectors int64
		format  bool // false: FM_FAT may abort
	}{
		{"1GiB", 1 << 21, true},
		{"1GiB+32", 1<<21 + 32, true},
		{"2GiB-band-start", 4193952, true},
		{"2GiB-band-end", 4194015, true},
		{"4GiB-band-start", 8387552, false},
		{"4GiB-band-end", 8387679, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !checkMkfs(t, tc.sectors) && tc.format {
				t.Errorf("%d sectors: format failed", tc.sectors)
			}
		})
	}
	t.Run("FAT12-FAT16-boundary", func(t *testing.T) {
		for _, r := range [][2]int64{{8200, 8300}, {16440, 16470}} {
			for s := r[0]; s <= r[1]; s++ {
				if !checkMkfs(t, s) {
					t.Errorf("%d sectors: format failed", s)
				}
			}
		}
	})
	t.Run("below-1GiB", func(t *testing.T) {
		for _, mib := range []int64{16, 32, 128, 512, 1023} {
			if !checkMkfs(t, mib<<11) {
				t.Errorf("%d MiB: format failed", mib)
			}
		}
	})
}
