package hdiff

import (
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

type readerEntry struct {
	r   io.ReaderAt
	err error
}

type writerEntry struct {
	w   io.Writer
	err error
}

var (
	handleSeq atomic.Uintptr
	handleMu  sync.RWMutex
	readers   = make(map[uintptr]*readerEntry)
	writers   = make(map[uintptr]*writerEntry)

	readAtCbPtr uintptr
	writeCbPtr  uintptr
)

func initCallbacks() {
	readAtCbPtr = purego.NewCallback(func(ctx uintptr, pos uint64, bufPtr uintptr, length uintptr) int32 {
		handleMu.RLock()
		entry := readers[ctx]
		handleMu.RUnlock()
		if entry == nil {
			return 0
		}
		buf := unsafe.Slice((*byte)(unsafe.Pointer(bufPtr)), length)
		n, err := entry.r.ReadAt(buf, int64(pos))
		if err != nil && (err != io.EOF || uintptr(n) < length) {
			entry.err = err
			return 0
		}
		if uintptr(n) != length {
			entry.err = io.ErrUnexpectedEOF
			return 0
		}
		return 1
	})

	writeCbPtr = purego.NewCallback(func(ctx uintptr, bufPtr uintptr, length uintptr) int32 {
		handleMu.RLock()
		entry := writers[ctx]
		handleMu.RUnlock()
		if entry == nil {
			return 0
		}
		buf := unsafe.Slice((*byte)(unsafe.Pointer(bufPtr)), length)
		n, err := entry.w.Write(buf)
		if err != nil {
			entry.err = err
			return 0
		}
		if uintptr(n) != length {
			entry.err = io.ErrShortWrite
			return 0
		}
		return 1
	})
}

func registerReader(r io.ReaderAt) (uintptr, *readerEntry) {
	id := handleSeq.Add(1)
	entry := &readerEntry{r: r}
	handleMu.Lock()
	readers[id] = entry
	handleMu.Unlock()
	return id, entry
}

func unregisterReader(id uintptr) {
	handleMu.Lock()
	delete(readers, id)
	handleMu.Unlock()
}

func registerWriter(w io.Writer) (uintptr, *writerEntry) {
	id := handleSeq.Add(1)
	entry := &writerEntry{w: w}
	handleMu.Lock()
	writers[id] = entry
	handleMu.Unlock()
	return id, entry
}

func unregisterWriter(id uintptr) {
	handleMu.Lock()
	delete(writers, id)
	handleMu.Unlock()
}

// DiffStream computes a binary diff from oldData (of oldSize bytes) to newData (of newSize bytes)
// and streams the resulting patch into out without buffering full files in memory.
func DiffStream(oldData io.ReaderAt, oldSize int64, newData io.ReaderAt, newSize int64, out io.Writer, compress CompressType) error {
	if err := ensureLoaded(); err != nil {
		return err
	}
	if oldSize < 0 || newSize < 0 {
		return fmt.Errorf("negative size: old=%d new=%d", oldSize, newSize)
	}

	oldID, oldEntry := registerReader(oldData)
	defer unregisterReader(oldID)
	newID, newEntry := registerReader(newData)
	defer unregisterReader(newID)
	outID, outEntry := registerWriter(out)
	defer unregisterWriter(outID)

	rc := cCbDiff(
		uint64(oldSize), oldID, readAtCbPtr,
		uint64(newSize), newID, readAtCbPtr,
		outID, writeCbPtr,
		int32(compress),
		defaultMatchBlockSize,
	)
	if rc != 0 {
		if oldEntry.err != nil {
			return fmt.Errorf("hdiff_cb_diff old read: %w", oldEntry.err)
		}
		if newEntry.err != nil {
			return fmt.Errorf("hdiff_cb_diff new read: %w", newEntry.err)
		}
		if outEntry.err != nil {
			return fmt.Errorf("hdiff_cb_diff out write: %w", outEntry.err)
		}
		return fmt.Errorf("hdiff_cb_diff failed with code %d", rc)
	}
	return nil
}

// PatchStream applies diffData (of diffSize bytes) to oldData (of oldSize bytes)
// and streams the reconstructed output into out without buffering full files in memory.
func PatchStream(oldData io.ReaderAt, oldSize int64, diffData io.ReaderAt, diffSize int64, out io.Writer, compress CompressType) error {
	if err := ensureLoaded(); err != nil {
		return err
	}
	if oldSize < 0 || diffSize < 0 {
		return fmt.Errorf("negative size: old=%d diff=%d", oldSize, diffSize)
	}

	oldID, oldEntry := registerReader(oldData)
	defer unregisterReader(oldID)
	diffID, diffEntry := registerReader(diffData)
	defer unregisterReader(diffID)
	outID, outEntry := registerWriter(out)
	defer unregisterWriter(outID)

	rc := cCbPatch(
		uint64(oldSize), oldID, readAtCbPtr,
		uint64(diffSize), diffID, readAtCbPtr,
		outID, writeCbPtr,
		int32(compress),
	)
	if rc != 0 {
		if oldEntry.err != nil {
			return fmt.Errorf("hdiff_cb_patch old read: %w", oldEntry.err)
		}
		if diffEntry.err != nil {
			return fmt.Errorf("hdiff_cb_patch diff read: %w", diffEntry.err)
		}
		if outEntry.err != nil {
			return fmt.Errorf("hdiff_cb_patch out write: %w", outEntry.err)
		}
		return fmt.Errorf("hdiff_cb_patch failed with code %d", rc)
	}
	return nil
}
