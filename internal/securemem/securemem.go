// Package securemem is the Go side of the native C++ layer (securemem.cpp).
//
// It provides buffers that live outside the Go heap, are locked in RAM when
// the OS allows it and are wiped before release.
//
// Note: this is defence in depth. Text received from Telegram arrives as Go
// strings, and the Go crypto libraries keep internal copies of key material;
// those cannot be wiped from here.
package securemem

/*
#cgo CXXFLAGS: -std=c++17 -O2 -Wall -Wextra
#include "securemem.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"
)

// ErrAlloc is returned when the native allocation fails.
var ErrAlloc = errors.New("secure memory allocation failed")

// Buffer is a fixed-capacity byte buffer allocated by the native layer.
type Buffer struct {
	ptr      unsafe.Pointer
	capacity int
	length   int
	locked   bool
}

// New allocates a zeroed buffer of the given size. Its length equals size.
func New(size int) (*Buffer, error) {
	if size <= 0 {
		return nil, fmt.Errorf("secure buffer: invalid size %d", size)
	}
	var locked C.int
	ptr := C.sm_alloc(C.size_t(size), &locked)
	if ptr == nil {
		return nil, ErrAlloc
	}
	b := &Buffer{ptr: ptr, capacity: size, length: size, locked: locked != 0}
	runtime.SetFinalizer(b, (*Buffer).Destroy)
	return b, nil
}

// FromBytes copies src into a new secure buffer. The caller remains
// responsible for wiping src.
func FromBytes(src []byte) (*Buffer, error) {
	size := len(src)
	if size == 0 {
		size = 1
	}
	b, err := New(size)
	if err != nil {
		return nil, err
	}
	copy(b.Full(), src)
	b.SetLen(len(src))
	return b, nil
}

// FromString copies s into a new secure buffer.
func FromString(s string) (*Buffer, error) {
	size := len(s)
	if size == 0 {
		size = 1
	}
	b, err := New(size)
	if err != nil {
		return nil, err
	}
	copy(b.Full(), s)
	b.SetLen(len(s))
	return b, nil
}

// Bytes returns the used part of the buffer. The slice is only valid until
// Destroy is called.
func (b *Buffer) Bytes() []byte {
	if b == nil || b.ptr == nil {
		return nil
	}
	return unsafe.Slice((*byte)(b.ptr), b.capacity)[:b.length:b.length]
}

// Full returns the whole buffer, ignoring the current length.
func (b *Buffer) Full() []byte {
	if b == nil || b.ptr == nil {
		return nil
	}
	return unsafe.Slice((*byte)(b.ptr), b.capacity)
}

// Len returns the number of used bytes.
func (b *Buffer) Len() int {
	if b == nil || b.ptr == nil {
		return 0
	}
	return b.length
}

// SetLen changes the number of used bytes.
func (b *Buffer) SetLen(n int) {
	if n < 0 || n > b.capacity {
		panic("securemem: length out of range")
	}
	b.length = n
}

// Locked reports whether the memory is locked in RAM (not swappable).
func (b *Buffer) Locked() bool {
	return b != nil && b.locked
}

// Destroy wipes and releases the buffer. It is safe to call more than once
// and on a nil buffer.
func (b *Buffer) Destroy() {
	if b == nil || b.ptr == nil {
		return
	}
	C.sm_free(b.ptr, C.size_t(b.capacity))
	b.ptr = nil
	b.length = 0
	runtime.SetFinalizer(b, nil)
}

// Wipe zeroes a regular Go byte slice using the native wiper.
func Wipe(b []byte) {
	if len(b) == 0 {
		return
	}
	C.sm_wipe(unsafe.Pointer(&b[0]), C.size_t(len(b)))
}

// HardenProcess disables core dumps (macOS/Linux) or crash dialogs (Windows).
func HardenProcess() error {
	if C.sm_harden_process() != C.SM_OK {
		return errors.New("could not disable core dumps")
	}
	return nil
}
