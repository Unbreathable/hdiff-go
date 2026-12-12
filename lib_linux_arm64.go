//go:build linux && arm64

package hdiff

import _ "embed"

//go:embed lib/libhdiff_shim_linux_arm64.so
var embeddedLib []byte

const embeddedLibName = "libhdiff_shim_linux_arm64.so"
