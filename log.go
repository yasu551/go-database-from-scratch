package kv

import (
	"os"
	"path"
	"syscall"
)

// Log handles append-only file storage for entries.
type Log struct {
	FileName string
	fp       *os.File
}

// NewLog creates a new Log instance with the given file path.
func NewLog(fileName string) *Log {
	return &Log{
		FileName: fileName,
	}
}

// Open opens or creates the log file for reading and writing.
func (l *Log) Open() error {
	fp, err := os.OpenFile(l.FileName, os.O_RDWR|os.O_CREATE, 0644)
	if err != nil {
		return err
	}
	l.fp = fp

	// Sync directory to ensure file existence is durable
	if err := syncDir(l.FileName); err != nil {
		l.fp.Close()
		return err
	}

	return nil
}

// Close closes the log file.
func (l *Log) Close() error {
	if l.fp == nil {
		return nil
	}
	return l.fp.Close()
}

// Write appends an entry to the log file and syncs to disk.
func (l *Log) Write(ent *Entry) error {
	if _, err := l.fp.Write(ent.Encode()); err != nil {
		return err
	}
	return l.fp.Sync()
}

// Read reads the next entry from the log file.
// Returns io.EOF when the end of the file is reached.
func (l *Log) Read() (*Entry, error) {
	ent := &Entry{}
	if err := ent.Decode(l.fp); err != nil {
		return nil, err
	}
	return ent, nil
}

// Rewind resets the file position to the beginning for reading.
func (l *Log) Rewind() error {
	_, err := l.fp.Seek(0, 0)
	return err
}

// syncDir syncs the parent directory to ensure file metadata is durable.
func syncDir(file string) error {
	flags := os.O_RDONLY | syscall.O_DIRECTORY
	dirfd, err := syscall.Open(path.Dir(file), flags, 0o644)
	if err != nil {
		return err
	}
	defer syscall.Close(dirfd)
	return syscall.Fsync(dirfd)
}
