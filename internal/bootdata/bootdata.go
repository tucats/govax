package bootdata

import (
	"io/fs"
)

// FS serves the embedded files by their bare name (e.g. "startup.com"),
// rather than "files/startup.com"). Which build embeds them, and how, is
// embed_files.go's and embed_zip.go's (internal/embedzip).
var FS fs.FS = files
