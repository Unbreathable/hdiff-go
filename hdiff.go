// Package hdiff provides purego (CGO_ENABLED=0) bindings for HDiffPatch binary diffing and patching.
package hdiff

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type CompressType int32

const (
	CompressNone CompressType = 0
	CompressZlib CompressType = 1
	CompressZstd CompressType = 2
)

const defaultMatchBlockSize = 1 << 6 // 64 bytes

var (
	initOnce sync.Once
	initErr  error

	cDiff    func(oldPtr uintptr, oldLen uintptr, newPtr uintptr, newLen uintptr, compress int32, matchBlockSize uintptr, outPtr *uintptr, outLen *uintptr) int32
	cPatch   func(oldPtr uintptr, oldLen uintptr, diffPtr uintptr, diffLen uintptr, compress int32, outPtr *uintptr, outLen *uintptr) int32
	cFree    func(ptr uintptr)
	cCbDiff  func(oldSize uint64, oldCtx uintptr, oldRead uintptr, newSize uint64, newCtx uintptr, newRead uintptr, outCtx uintptr, outWrite uintptr, compress int32, matchBlockSize uintptr) int32
	cCbPatch func(oldSize uint64, oldCtx uintptr, oldRead uintptr, diffSize uint64, diffCtx uintptr, diffRead uintptr, outCtx uintptr, outWrite uintptr, compress int32) int32
)

func ensureLoaded() error {
	initOnce.Do(func() {
		dir, err := os.MkdirTemp("", "hdiff-go-*")
		if err != nil {
			initErr = fmt.Errorf("create temp dir for hdiff lib: %w", err)
			return
		}
		libPath := filepath.Join(dir, embeddedLibName)
		if err := os.WriteFile(libPath, embeddedLib, 0o700); err != nil {
			initErr = fmt.Errorf("write hdiff lib: %w", err)
			return
		}

		handle, err := openLibrary(libPath)
		if err != nil {
			initErr = fmt.Errorf("open %s: %w", libPath, err)
			return
		}

		purego.RegisterLibFunc(&cDiff, handle, "hdiff_stream_diff")
		purego.RegisterLibFunc(&cPatch, handle, "hdiff_stream_patch")
		purego.RegisterLibFunc(&cFree, handle, "hdiff_free")
		purego.RegisterLibFunc(&cCbDiff, handle, "hdiff_cb_diff")
		purego.RegisterLibFunc(&cCbPatch, handle, "hdiff_cb_patch")
		initCallbacks()
	})
	return initErr
}

func slicePtr(b []byte) uintptr {
	if len(b) == 0 {
		return 0
	}
	return uintptr(unsafe.Pointer(&b[0]))
}

// Diff creates a binary diff transforming oldData into newData.
func Diff(oldData, newData []byte, compress CompressType) ([]byte, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}

	var outPtr, outLen uintptr
	rc := cDiff(
		slicePtr(oldData), uintptr(len(oldData)),
		slicePtr(newData), uintptr(len(newData)),
		int32(compress),
		defaultMatchBlockSize,
		&outPtr, &outLen,
	)
	if rc != 0 {
		return nil, fmt.Errorf("hdiff_stream_diff failed with code %d", rc)
	}
	defer cFree(outPtr)

	if outLen == 0 {
		return []byte{}, nil
	}
	result := make([]byte, outLen)
	copy(result, unsafe.Slice((*byte)(unsafe.Pointer(outPtr)), outLen))
	return result, nil
}

// Patch applies diffData to oldData to reconstruct the new data.
func Patch(oldData, diffData []byte, compress CompressType) ([]byte, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}

	var outPtr, outLen uintptr
	rc := cPatch(
		slicePtr(oldData), uintptr(len(oldData)),
		slicePtr(diffData), uintptr(len(diffData)),
		int32(compress),
		&outPtr, &outLen,
	)
	if rc != 0 {
		return nil, fmt.Errorf("hdiff_stream_patch failed with code %d", rc)
	}
	defer cFree(outPtr)

	if outLen == 0 {
		return []byte{}, nil
	}
	result := make([]byte, outLen)
	copy(result, unsafe.Slice((*byte)(unsafe.Pointer(outPtr)), outLen))
	return result, nil
}
