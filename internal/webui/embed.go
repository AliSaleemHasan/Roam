package webui

import "io/fs"

// Dist is the compiled PWA filesystem.
// It is nil when the binary is built without -tags embedweb.
var Dist fs.FS
