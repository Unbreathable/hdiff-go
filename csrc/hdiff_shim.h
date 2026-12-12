#ifndef HDIFF_SHIM_H
#define HDIFF_SHIM_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef enum {
    HDIFF_COMPRESS_NONE = 0,
    HDIFF_COMPRESS_ZLIB = 1,
    HDIFF_COMPRESS_ZSTD = 2
} hdiff_compress_type_t;

// Create a compressed binary diff using HDiffPatch's streaming API
// (create_compressed_diff_stream).
// On success, allocates *out_diff (caller must free with hdiff_free) and sets *out_diff_len.
// Returns 0 on success, non-zero on error.
int hdiff_stream_diff(
    const uint8_t* old_data, size_t old_len,
    const uint8_t* new_data, size_t new_len,
    int compress_type,
    size_t match_block_size,
    uint8_t** out_diff, size_t* out_diff_len
);

// Apply a compressed binary diff using HDiffPatch's streaming API
// (getCompressedDiffInfo + patch_decompress).
// On success, allocates *out_new (caller must free with hdiff_free) and sets *out_new_len.
// Returns 0 on success, non-zero on error.
int hdiff_stream_patch(
    const uint8_t* old_data, size_t old_len,
    const uint8_t* diff_data, size_t diff_len,
    int compress_type,
    uint8_t** out_new, size_t* out_new_len
);

void hdiff_free(void* ptr);

#ifdef __cplusplus
}
#endif

#endif // HDIFF_SHIM_H
