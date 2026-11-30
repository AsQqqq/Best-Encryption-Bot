#include "securemem.h"

#include <atomic>
#include <cstddef>
#include <cstdint>

#if defined(_WIN32)
#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#include <windows.h>
#else
#include <sys/mman.h>
#include <sys/resource.h>
#include <unistd.h>
#endif

namespace {

std::size_t page_size() {
#if defined(_WIN32)
    SYSTEM_INFO info;
    GetSystemInfo(&info);
    return info.dwPageSize > 0 ? static_cast<std::size_t>(info.dwPageSize) : 4096;
#else
    const long page = sysconf(_SC_PAGESIZE);
    return page > 0 ? static_cast<std::size_t>(page) : 4096;
#endif
}

// Rounds `size` up to a whole number of pages. Returns 0 on overflow.
std::size_t round_to_pages(std::size_t size) {
    const std::size_t page = page_size();
    if (size == 0) {
        size = 1;
    }
    if (size > SIZE_MAX - page) {
        return 0;
    }
    return ((size + page - 1) / page) * page;
}

void secure_wipe(void* ptr, std::size_t size) {
    if (ptr == nullptr || size == 0) {
        return;
    }
#if defined(_WIN32)
    SecureZeroMemory(ptr, size);
#else
    volatile unsigned char* p = static_cast<volatile unsigned char*>(ptr);
    for (std::size_t i = 0; i < size; ++i) {
        p[i] = 0;
    }
    std::atomic_signal_fence(std::memory_order_seq_cst);
#endif
}

}  // namespace

extern "C" {

void* sm_alloc(size_t size, int* locked) {
    if (locked != nullptr) {
        *locked = 0;
    }
    const std::size_t total = round_to_pages(size);
    if (total == 0) {
        return nullptr;
    }

#if defined(_WIN32)
    void* ptr = VirtualAlloc(nullptr, total, MEM_COMMIT | MEM_RESERVE, PAGE_READWRITE);
    if (ptr == nullptr) {
        return nullptr;
    }
    if (VirtualLock(ptr, total) && locked != nullptr) {
        *locked = 1;
    }
#else
    void* ptr = mmap(nullptr, total, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON, -1, 0);
    if (ptr == MAP_FAILED) {
        return nullptr;
    }
#if defined(MADV_DONTDUMP)
    madvise(ptr, total, MADV_DONTDUMP);
#endif
#if defined(MADV_NOCORE)
    madvise(ptr, total, MADV_NOCORE);
#endif
    if (mlock(ptr, total) == 0 && locked != nullptr) {
        *locked = 1;
    }
#endif
    return ptr;
}

void sm_free(void* ptr, size_t size) {
    if (ptr == nullptr) {
        return;
    }
    const std::size_t total = round_to_pages(size);
    if (total == 0) {
        return;
    }
    secure_wipe(ptr, total);
#if defined(_WIN32)
    VirtualUnlock(ptr, total);
    VirtualFree(ptr, 0, MEM_RELEASE);
#else
    munlock(ptr, total);
    munmap(ptr, total);
#endif
}

void sm_wipe(void* ptr, size_t size) {
    secure_wipe(ptr, size);
}

int sm_harden_process(void) {
#if defined(_WIN32)
    SetErrorMode(SEM_FAILCRITICALERRORS | SEM_NOGPFAULTERRORBOX);
    return SM_OK;
#else
    struct rlimit limit;
    limit.rlim_cur = 0;
    limit.rlim_max = 0;
    return setrlimit(RLIMIT_CORE, &limit) == 0 ? SM_OK : SM_ERR_IO;
#endif
}

}  // extern "C"
