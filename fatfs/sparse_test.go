//go:build !tinygo

package fatfs

import (
	"encoding/binary"
	"testing"
)

// sparseDevice stores only written 512 byte sectors, so test volumes of many
// GiB need little memory.
type sparseDevice struct {
	size int64
	data map[int64][]byte
}

// newSparseDevice drops the data when the test ends, because Configure keeps
// the FATFS and its device reachable through gopointer.
func newSparseDevice(t *testing.T, sectors int64) *sparseDevice {
	d := &sparseDevice{size: sectors * 512, data: map[int64][]byte{}}
	t.Cleanup(func() { d.data = map[int64][]byte{} })
	return d
}

func (d *sparseDevice) ReadAt(p []byte, off int64) (int, error) {
	for i := 0; i < len(p); i += 512 {
		if s := d.data[(off+int64(i))/512]; s == nil {
			clear(p[i : i+512])
		} else {
			copy(p[i:i+512], s)
		}
	}
	return len(p), nil
}

func (d *sparseDevice) WriteAt(p []byte, off int64) (int, error) {
	for i := 0; i < len(p); i += 512 {
		d.data[(off+int64(i))/512] = append([]byte(nil), p[i:i+512]...)
	}
	return len(p), nil
}

func (d *sparseDevice) Size() int64                      { return d.size }
func (d *sparseDevice) WriteBlockSize() int64            { return 512 }
func (d *sparseDevice) EraseBlockSize() int64            { return 512 }
func (d *sparseDevice) EraseBlocks(start, n int64) error { return nil }

type volume struct {
	sysID         byte // MBR partition type
	spc, clusters int64
}

// readVolume reads the first MBR partition and its boot sector. The cluster
// count follows fatgen103, FAT Type Determination.
func readVolume(d *sparseDevice) volume {
	var mbr, bs [512]byte
	d.ReadAt(mbr[:], 0)
	d.ReadAt(bs[:], int64(binary.LittleEndian.Uint32(mbr[0x1C6:]))*512)
	rootSectors := (int64(binary.LittleEndian.Uint16(bs[17:]))*32 + 511) / 512
	fatSize := int64(binary.LittleEndian.Uint16(bs[22:]))
	if fatSize == 0 {
		fatSize = int64(binary.LittleEndian.Uint32(bs[36:]))
	}
	total := int64(binary.LittleEndian.Uint16(bs[19:]))
	if total == 0 {
		total = int64(binary.LittleEndian.Uint32(bs[32:]))
	}
	data := total - int64(binary.LittleEndian.Uint16(bs[14:])) - int64(bs[16])*fatSize - rootSectors
	spc := int64(bs[13])
	return volume{sysID: mbr[0x1C2], spc: spc, clusters: data / spc}
}
