package kv

import (
	"io"
)

// KV is a log-structured key-value store.
type KV struct {
	mem  map[string][]byte
	log  *Log
	path string
}

// NewKV creates a new KV store with the given file path.
func NewKV(path string) *KV {
	return &KV{
		mem:  make(map[string][]byte),
		log:  NewLog(path),
		path: path,
	}
}

// Open initializes the database by loading all entries from the log file.
func (kv *KV) Open() error {
	if err := kv.log.Open(); err != nil {
		return err
	}

	// Replay the log to restore state
	if err := kv.log.Rewind(); err != nil {
		return err
	}

	for {
		ent, err := kv.log.Read()
		if err == io.EOF {
			break
		}
		if err == ErrBadSum || err == io.ErrUnexpectedEOF {
			// Incomplete or corrupted record detected, stop here
			break
		}
		if err != nil {
			return err
		}

		// Apply entry to in-memory map
		key := string(ent.Key)
		if ent.Deleted {
			delete(kv.mem, key)
		} else {
			kv.mem[key] = ent.Val
		}
	}

	return nil
}

// Close closes the database.
func (kv *KV) Close() error {
	return kv.log.Close()
}

// Get retrieves the value for the given key.
// Returns (value, true, nil) if found, (nil, false, nil) if not found.
func (kv *KV) Get(key []byte) (val []byte, ok bool, err error) {
	v, exists := kv.mem[string(key)]
	if !exists {
		return nil, false, nil
	}
	// Return a copy to prevent modification
	result := make([]byte, len(v))
	copy(result, v)
	return result, true, nil
}

// Set stores the key-value pair.
// Returns (true, nil) if a new key was added, (false, nil) if updated.
func (kv *KV) Set(key []byte, val []byte) (updated bool, err error) {
	keyStr := string(key)
	_, exists := kv.mem[keyStr]

	// Write to log first
	ent := &Entry{
		Key:     key,
		Val:     val,
		Deleted: false,
	}
	if err := kv.log.Write(ent); err != nil {
		return false, err
	}

	// Update in-memory map
	kv.mem[keyStr] = val

	return exists, nil
}

// Del deletes the key from the store.
// Returns (true, nil) if the key was deleted, (false, nil) if not found.
func (kv *KV) Del(key []byte) (deleted bool, err error) {
	keyStr := string(key)
	_, exists := kv.mem[keyStr]
	if !exists {
		return false, nil
	}

	// Write delete marker to log
	ent := &Entry{
		Key:     key,
		Val:     nil,
		Deleted: true,
	}
	if err := kv.log.Write(ent); err != nil {
		return false, err
	}

	// Remove from in-memory map
	delete(kv.mem, keyStr)

	return true, nil
}
