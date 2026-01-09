package kv

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestEntryEncodeDecode(t *testing.T) {
	tests := []struct {
		name    string
		key     []byte
		val     []byte
		deleted bool
	}{
		{"simple", []byte("hello"), []byte("world"), false},
		{"empty value", []byte("key"), []byte{}, false},
		{"deleted", []byte("key"), nil, true},
		{"binary data", []byte{0x00, 0x01, 0x02}, []byte{0xff, 0xfe, 0xfd}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ent := &Entry{
				Key:     tt.key,
				Val:     tt.val,
				Deleted: tt.deleted,
			}

			encoded := ent.Encode()
			decoded := &Entry{}
			reader := bytes.NewReader(encoded)
			err := decoded.Decode(reader)

			if err != nil {
				t.Fatalf("Decode failed: %v", err)
			}

			if !bytes.Equal(decoded.Key, tt.key) {
				t.Errorf("Key mismatch: got %v, want %v", decoded.Key, tt.key)
			}
			if !bytes.Equal(decoded.Val, tt.val) {
				t.Errorf("Val mismatch: got %v, want %v", decoded.Val, tt.val)
			}
			if decoded.Deleted != tt.deleted {
				t.Errorf("Deleted mismatch: got %v, want %v", decoded.Deleted, tt.deleted)
			}
		})
	}
}

func TestEntryBadChecksum(t *testing.T) {
	ent := &Entry{
		Key: []byte("hello"),
		Val: []byte("world"),
	}
	encoded := ent.Encode()

	// Corrupt the key data (after the 13-byte header)
	encoded[headerSize] ^= 0xff

	decoded := &Entry{}
	reader := bytes.NewReader(encoded)
	err := decoded.Decode(reader)

	if err != ErrBadSum {
		t.Errorf("Expected ErrBadSum, got: %v", err)
	}
}

func TestLogWriteRead(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "test.log")

	log := NewLog(logPath)
	if err := log.Open(); err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	entries := []*Entry{
		{Key: []byte("key1"), Val: []byte("val1"), Deleted: false},
		{Key: []byte("key2"), Val: []byte("val2"), Deleted: false},
		{Key: []byte("key1"), Val: nil, Deleted: true},
	}

	for _, ent := range entries {
		if err := log.Write(ent); err != nil {
			t.Fatalf("Write failed: %v", err)
		}
	}

	// Rewind and read back
	if err := log.Rewind(); err != nil {
		t.Fatalf("Rewind failed: %v", err)
	}

	for i, expected := range entries {
		ent, err := log.Read()
		if err != nil {
			t.Fatalf("Read %d failed: %v", i, err)
		}

		if !bytes.Equal(ent.Key, expected.Key) {
			t.Errorf("Entry %d key mismatch", i)
		}
		if !bytes.Equal(ent.Val, expected.Val) {
			t.Errorf("Entry %d val mismatch", i)
		}
		if ent.Deleted != expected.Deleted {
			t.Errorf("Entry %d deleted mismatch", i)
		}
	}

	// Should get EOF
	_, err := log.Read()
	if err != io.EOF {
		t.Errorf("Expected EOF, got: %v", err)
	}

	if err := log.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
}

func TestKVBasicOperations(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	db := NewKV(dbPath)
	if err := db.Open(); err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	// Test Set and Get
	updated, err := db.Set([]byte("key1"), []byte("value1"))
	if err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	if updated {
		t.Error("Set should return false for new key")
	}

	val, ok, err := db.Get([]byte("key1"))
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if !ok {
		t.Error("Get should return true for existing key")
	}
	if !bytes.Equal(val, []byte("value1")) {
		t.Errorf("Got %s, want value1", val)
	}

	// Test update
	updated, err = db.Set([]byte("key1"), []byte("value1-updated"))
	if err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	if !updated {
		t.Error("Set should return true for existing key")
	}

	val, ok, err = db.Get([]byte("key1"))
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if !bytes.Equal(val, []byte("value1-updated")) {
		t.Errorf("Got %s, want value1-updated", val)
	}

	// Test Get non-existent key
	_, ok, err = db.Get([]byte("nonexistent"))
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if ok {
		t.Error("Get should return false for non-existent key")
	}

	// Test Del
	deleted, err := db.Del([]byte("key1"))
	if err != nil {
		t.Fatalf("Del failed: %v", err)
	}
	if !deleted {
		t.Error("Del should return true for existing key")
	}

	_, ok, err = db.Get([]byte("key1"))
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if ok {
		t.Error("Get should return false for deleted key")
	}

	// Test Del non-existent key
	deleted, err = db.Del([]byte("nonexistent"))
	if err != nil {
		t.Fatalf("Del failed: %v", err)
	}
	if deleted {
		t.Error("Del should return false for non-existent key")
	}

	if err := db.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
}

func TestKVPersistence(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	// First session: write data
	db := NewKV(dbPath)
	if err := db.Open(); err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	db.Set([]byte("key1"), []byte("value1"))
	db.Set([]byte("key2"), []byte("value2"))
	db.Del([]byte("key1"))
	db.Set([]byte("key3"), []byte("value3"))

	if err := db.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Second session: read data
	db2 := NewKV(dbPath)
	if err := db2.Open(); err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	// key1 should be deleted
	_, ok, _ := db2.Get([]byte("key1"))
	if ok {
		t.Error("key1 should be deleted")
	}

	// key2 should exist
	val, ok, _ := db2.Get([]byte("key2"))
	if !ok {
		t.Error("key2 should exist")
	}
	if !bytes.Equal(val, []byte("value2")) {
		t.Errorf("key2 value mismatch")
	}

	// key3 should exist
	val, ok, _ = db2.Get([]byte("key3"))
	if !ok {
		t.Error("key3 should exist")
	}
	if !bytes.Equal(val, []byte("value3")) {
		t.Errorf("key3 value mismatch")
	}

	if err := db2.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
}

func TestKVCorruptedFile(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	// First session: write some data
	db := NewKV(dbPath)
	if err := db.Open(); err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	db.Set([]byte("key1"), []byte("value1"))
	db.Set([]byte("key2"), []byte("value2"))

	if err := db.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Corrupt the file by appending garbage
	f, err := os.OpenFile(dbPath, os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		t.Fatalf("Failed to open file for corruption: %v", err)
	}
	f.Write([]byte("garbage"))
	f.Close()

	// Second session: should recover valid entries
	db2 := NewKV(dbPath)
	if err := db2.Open(); err != nil {
		t.Fatalf("Open should succeed even with corruption: %v", err)
	}

	// Valid entries should still be readable
	val, ok, _ := db2.Get([]byte("key1"))
	if !ok {
		t.Error("key1 should still be readable")
	}
	if !bytes.Equal(val, []byte("value1")) {
		t.Errorf("key1 value mismatch")
	}

	val, ok, _ = db2.Get([]byte("key2"))
	if !ok {
		t.Error("key2 should still be readable")
	}
	if !bytes.Equal(val, []byte("value2")) {
		t.Errorf("key2 value mismatch")
	}

	if err := db2.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
}
