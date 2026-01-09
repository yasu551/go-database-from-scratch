package kv

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
)

// ErrBadSum is returned when a record's checksum doesn't match.
var ErrBadSum = errors.New("bad checksum")

// Entry represents a single key-value record in the log.
type Entry struct {
	Key     []byte
	Val     []byte
	Deleted bool
}

// Record format:
// | crc32   | key size | val size | deleted | key data | val data |
// | 4 bytes | 4 bytes  | 4 bytes  | 1 byte  |   ...    |   ...    |

const headerSize = 4 + 4 + 4 + 1 // crc32 + key size + val size + deleted

// Encode serializes the entry into a byte slice with a CRC32 checksum.
func (e *Entry) Encode() []byte {
	keyLen := len(e.Key)
	valLen := len(e.Val)
	totalSize := headerSize + keyLen + valLen
	data := make([]byte, totalSize)

	// Write header (after crc32 placeholder)
	binary.LittleEndian.PutUint32(data[4:8], uint32(keyLen))
	binary.LittleEndian.PutUint32(data[8:12], uint32(valLen))
	if e.Deleted {
		data[12] = 1
	} else {
		data[12] = 0
	}

	// Write key and value
	copy(data[headerSize:], e.Key)
	copy(data[headerSize+keyLen:], e.Val)

	// Calculate and write CRC32 checksum (covers everything after crc32 field)
	checksum := crc32.ChecksumIEEE(data[4:])
	binary.LittleEndian.PutUint32(data[0:4], checksum)

	return data
}

// Decode reads an entry from the given reader.
// Returns io.EOF at end of file, io.ErrUnexpectedEOF for incomplete records,
// or ErrBadSum for checksum mismatches.
func (e *Entry) Decode(r io.Reader) error {
	// Read header
	header := make([]byte, headerSize)
	if _, err := io.ReadFull(r, header); err != nil {
		return err
	}

	storedCRC := binary.LittleEndian.Uint32(header[0:4])
	keyLen := binary.LittleEndian.Uint32(header[4:8])
	valLen := binary.LittleEndian.Uint32(header[8:12])
	e.Deleted = header[12] == 1

	// Read key and value
	e.Key = make([]byte, keyLen)
	e.Val = make([]byte, valLen)

	if _, err := io.ReadFull(r, e.Key); err != nil {
		return err
	}
	if _, err := io.ReadFull(r, e.Val); err != nil {
		return err
	}

	// Verify checksum
	// Reconstruct the data that was checksummed (header[4:] + key + val)
	checksumData := make([]byte, headerSize-4+int(keyLen)+int(valLen))
	copy(checksumData[0:], header[4:])
	copy(checksumData[headerSize-4:], e.Key)
	copy(checksumData[headerSize-4+int(keyLen):], e.Val)

	computedCRC := crc32.ChecksumIEEE(checksumData)
	if storedCRC != computedCRC {
		return ErrBadSum
	}

	return nil
}
