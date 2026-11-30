// Native (C++) secure memory layer used by the Go code via cgo.
//
// Responsibilities:
//   * allocate page-aligned buffers outside the Go heap, lock them in RAM
//     (mlock / VirtualLock) so they are not swapped to disk, exclude them
//     from core dumps where supported, and wipe them before release;
//   * wipe arbitrary memory in a way the compiler cannot optimise away;
//   * disable core dumps / crash dialogs that could leak secrets.

#ifndef BEST_ENCRYPTION_BOT_SECUREMEM_H
#define BEST_ENCRYPTION_BOT_SECUREMEM_H

#include <stddef.h>

#ifdef __cplusplus
extern "C" {
#endif

#define SM_OK 0
#define SM_ERR_IO -2

// Allocates at least `size` zeroed bytes. `*locked` is set to 1 when the
// memory could be locked in RAM. Returns NULL on failure.
void* sm_alloc(size_t size, int* locked);

// Wipes, unlocks and releases memory obtained from sm_alloc. `size` must be
// the same value that was passed to sm_alloc.
void sm_free(void* ptr, size_t size);

// Overwrites `size` bytes at `ptr` with zeros; never optimised away.
void sm_wipe(void* ptr, size_t size);

// Disables core dumps (POSIX) or crash dialogs (Windows). Returns SM_OK on
// success.
int sm_harden_process(void);

#ifdef __cplusplus
}
#endif

#endif  // BEST_ENCRYPTION_BOT_SECUREMEM_H
