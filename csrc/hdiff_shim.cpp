#include "hdiff_shim.h"

#include <cstdlib>
#include <cstring>
#include <vector>
#include <exception>

#include "libHDiffPatch/HDiff/diff.h"
#include "libHDiffPatch/HPatch/patch.h"

#define IS_NOTICE_compress_canceled 0
#define _CompressPlugin_zlib
#define _CompressPlugin_zstd
#include "compress_plugin_demo.h"
#include "decompress_plugin_demo.h"

extern int _hdiff_is_out_diff_info;

namespace {

struct VecStreamOutput {
    hpatch_TStreamOutput base;
    std::vector<uint8_t>* buf;
};

hpatch_BOOL vec_stream_write(const hpatch_TStreamOutput* stream,
                             hpatch_StreamPos_t writeToPos,
                             const unsigned char* data,
                             const unsigned char* data_end) {
    auto* self = reinterpret_cast<VecStreamOutput*>(stream->streamImport);
    size_t len = static_cast<size_t>(data_end - data);
    size_t pos = static_cast<size_t>(writeToPos);
    if (pos + len > self->buf->size()) {
        self->buf->resize(pos + len);
    }
    if (len > 0) {
        std::memcpy(self->buf->data() + pos, data, len);
    }
    return hpatch_TRUE;
}

struct CbStreamInput {
    hpatch_TStreamInput base;
    uintptr_t ctx;
    hdiff_read_at_cb read_cb;
};

hpatch_BOOL cb_stream_read(const hpatch_TStreamInput* stream,
                           hpatch_StreamPos_t readFromPos,
                           unsigned char* out_data,
                           unsigned char* out_data_end) {
    auto* self = reinterpret_cast<CbStreamInput*>(stream->streamImport);
    size_t len = static_cast<size_t>(out_data_end - out_data);
    if (len == 0) return hpatch_TRUE;
    return self->read_cb(self->ctx, static_cast<uint64_t>(readFromPos), out_data, len) ? hpatch_TRUE : hpatch_FALSE;
}

struct CbStreamOutput {
    hpatch_TStreamOutput base;
    uintptr_t ctx;
    hdiff_write_cb write_cb;
};

hpatch_BOOL cb_stream_write(const hpatch_TStreamOutput* stream,
                            hpatch_StreamPos_t /*writeToPos*/,
                            const unsigned char* data,
                            const unsigned char* data_end) {
    auto* self = reinterpret_cast<CbStreamOutput*>(stream->streamImport);
    size_t len = static_cast<size_t>(data_end - data);
    if (len == 0) return hpatch_TRUE;
    return self->write_cb(self->ctx, data, len) ? hpatch_TRUE : hpatch_FALSE;
}

const hdiff_TCompress* get_compress_plugin(int compress_type) {
    switch (compress_type) {
        case HDIFF_COMPRESS_ZLIB:
            return &zlibCompressPlugin.base;
        case HDIFF_COMPRESS_ZSTD:
            return &zstdCompressPlugin.base;
        case HDIFF_COMPRESS_NONE:
        default:
            return nullptr;
    }
}

hpatch_TDecompress* get_decompress_plugin(int compress_type) {
    switch (compress_type) {
        case HDIFF_COMPRESS_ZLIB:
            return &zlibDecompressPlugin;
        case HDIFF_COMPRESS_ZSTD:
            return &zstdDecompressPlugin;
        case HDIFF_COMPRESS_NONE:
        default:
            return nullptr;
    }
}

} // namespace

extern "C" {

int hdiff_stream_diff(
    const uint8_t* old_data, size_t old_len,
    const uint8_t* new_data, size_t new_len,
    int compress_type,
    size_t match_block_size,
    uint8_t** out_diff, size_t* out_diff_len
) {
    if (!out_diff || !out_diff_len) return -1;
    *out_diff = nullptr;
    *out_diff_len = 0;
    _hdiff_is_out_diff_info = 0;

    try {
        hpatch_TStreamInput oldStream;
        hpatch_TStreamInput newStream;
        mem_as_hStreamInput(&oldStream, old_data, old_data + old_len);
        mem_as_hStreamInput(&newStream, new_data, new_data + new_len);

        std::vector<uint8_t> diffBuf;
        diffBuf.reserve(new_len / 4 + 256);

        VecStreamOutput outStream{};
        outStream.buf = &diffBuf;
        outStream.base.streamImport = &outStream;
        outStream.base.streamSize = static_cast<hpatch_StreamPos_t>(-1);
        outStream.base.read_writed = nullptr;
        outStream.base.write = vec_stream_write;

        if (match_block_size < kMatchBlockSize_min) {
            match_block_size = kMatchBlockSize_default;
        }

        const hdiff_TCompress* plugin = get_compress_plugin(compress_type);
        create_compressed_diff_stream(&newStream, &oldStream, &outStream.base,
                                      plugin, match_block_size, nullptr);

        uint8_t* result = static_cast<uint8_t*>(std::malloc(diffBuf.size() > 0 ? diffBuf.size() : 1));
        if (!result) return -2;
        if (!diffBuf.empty()) {
            std::memcpy(result, diffBuf.data(), diffBuf.size());
        }
        *out_diff = result;
        *out_diff_len = diffBuf.size();
        return 0;
    } catch (const std::exception&) {
        return -3;
    } catch (...) {
        return -4;
    }
}

int hdiff_stream_patch(
    const uint8_t* old_data, size_t old_len,
    const uint8_t* diff_data, size_t diff_len,
    int compress_type,
    uint8_t** out_new, size_t* out_new_len
) {
    if (!out_new || !out_new_len) return -1;
    *out_new = nullptr;
    *out_new_len = 0;

    hpatch_TStreamInput oldStream;
    hpatch_TStreamInput diffStream;
    mem_as_hStreamInput(&oldStream, old_data, old_data + old_len);
    mem_as_hStreamInput(&diffStream, diff_data, diff_data + diff_len);

    hpatch_compressedDiffInfo diffInfo{};
    if (!getCompressedDiffInfo(&diffInfo, &diffStream)) {
        return -2;
    }
    if (diffInfo.oldDataSize != old_len) {
        return -3;
    }

    hpatch_TDecompress* plugin = nullptr;
    if (diffInfo.compressedCount > 0) {
        plugin = get_decompress_plugin(compress_type);
        if (!plugin || !plugin->is_can_open(diffInfo.compressType)) {
            return -4;
        }
    }

    size_t newLen = static_cast<size_t>(diffInfo.newDataSize);
    uint8_t* result = static_cast<uint8_t*>(std::malloc(newLen > 0 ? newLen : 1));
    if (!result) return -5;

    hpatch_TStreamOutput newStream;
    mem_as_hStreamOutput(&newStream, result, result + newLen);

    if (!patch_decompress(&newStream, &oldStream, &diffStream, plugin)) {
        std::free(result);
        return -6;
    }

    *out_new = result;
    *out_new_len = newLen;
    return 0;
}

void hdiff_free(void* ptr) {
    std::free(ptr);
}

int hdiff_cb_diff(
    uint64_t old_size, uintptr_t old_ctx, hdiff_read_at_cb old_read,
    uint64_t new_size, uintptr_t new_ctx, hdiff_read_at_cb new_read,
    uintptr_t out_ctx, hdiff_write_cb out_write,
    int compress_type,
    size_t match_block_size
) {
    if (!old_read || !new_read || !out_write) return -1;
    _hdiff_is_out_diff_info = 0;

    try {
        CbStreamInput oldStream{};
        oldStream.ctx = old_ctx;
        oldStream.read_cb = old_read;
        oldStream.base.streamImport = &oldStream;
        oldStream.base.streamSize = static_cast<hpatch_StreamPos_t>(old_size);
        oldStream.base.read = cb_stream_read;

        CbStreamInput newStream{};
        newStream.ctx = new_ctx;
        newStream.read_cb = new_read;
        newStream.base.streamImport = &newStream;
        newStream.base.streamSize = static_cast<hpatch_StreamPos_t>(new_size);
        newStream.base.read = cb_stream_read;

        std::vector<uint8_t> diffBuf;
        diffBuf.reserve(4096);

        VecStreamOutput outStream{};
        outStream.buf = &diffBuf;
        outStream.base.streamImport = &outStream;
        outStream.base.streamSize = static_cast<hpatch_StreamPos_t>(-1);
        outStream.base.read_writed = nullptr;
        outStream.base.write = vec_stream_write;

        if (match_block_size < kMatchBlockSize_min) {
            match_block_size = kMatchBlockSize_default;
        }

        const hdiff_TCompress* plugin = get_compress_plugin(compress_type);
        create_compressed_diff_stream(&newStream.base, &oldStream.base, &outStream.base,
                                      plugin, match_block_size, nullptr);

        if (!diffBuf.empty()) {
            if (!out_write(out_ctx, diffBuf.data(), diffBuf.size())) {
                return -5;
            }
        }
        return 0;
    } catch (const std::exception&) {
        return -3;
    } catch (...) {
        return -4;
    }
}

int hdiff_cb_patch(
    uint64_t old_size, uintptr_t old_ctx, hdiff_read_at_cb old_read,
    uint64_t diff_size, uintptr_t diff_ctx, hdiff_read_at_cb diff_read,
    uintptr_t out_ctx, hdiff_write_cb out_write,
    int compress_type
) {
    if (!old_read || !diff_read || !out_write) return -1;

    CbStreamInput oldStream{};
    oldStream.ctx = old_ctx;
    oldStream.read_cb = old_read;
    oldStream.base.streamImport = &oldStream;
    oldStream.base.streamSize = static_cast<hpatch_StreamPos_t>(old_size);
    oldStream.base.read = cb_stream_read;

    CbStreamInput diffStream{};
    diffStream.ctx = diff_ctx;
    diffStream.read_cb = diff_read;
    diffStream.base.streamImport = &diffStream;
    diffStream.base.streamSize = static_cast<hpatch_StreamPos_t>(diff_size);
    diffStream.base.read = cb_stream_read;

    hpatch_compressedDiffInfo diffInfo{};
    if (!getCompressedDiffInfo(&diffInfo, &diffStream.base)) {
        return -2;
    }
    if (diffInfo.oldDataSize != static_cast<hpatch_StreamPos_t>(old_size)) {
        return -3;
    }

    hpatch_TDecompress* plugin = nullptr;
    if (diffInfo.compressedCount > 0) {
        plugin = get_decompress_plugin(compress_type);
        if (!plugin || !plugin->is_can_open(diffInfo.compressType)) {
            return -4;
        }
    }

    CbStreamOutput outStream{};
    outStream.ctx = out_ctx;
    outStream.write_cb = out_write;
    outStream.base.streamImport = &outStream;
    outStream.base.streamSize = diffInfo.newDataSize;
    outStream.base.read_writed = nullptr;
    outStream.base.write = cb_stream_write;

    if (!patch_decompress(&outStream.base, &oldStream.base, &diffStream.base, plugin)) {
        return -6;
    }
    return 0;
}

} // extern "C"
