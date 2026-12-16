package apis

import (
	"fmt"
	"mime"
	"net/http"
	"strings"

	"github.com/webitel/storage/model"
)

// The stored mime type is whatever the uploader claimed, so it decides
// nothing on its own. Only these types are rendered by the browser; anything
// else (html, svg, xml, ...) would run script in the application origin, so it
// is sent as an opaque attachment. Keep in sync with INLINE_SAFE_MIME_TYPES in
// webitel-ui-sdk openStorageFileInNewTab.
var inlineSafeMimeTypes = map[string]bool{
	"image/png":       true,
	"image/jpeg":      true,
	"image/gif":       true,
	"image/webp":      true,
	"image/avif":      true,
	"image/bmp":       true,
	"application/pdf": true,
	"text/plain":      true,
}

var inlineSafeMimePrefixes = []string{
	"audio/",
	"video/",
}

var mimeTypeAliases = map[string]string{
	"image/jpg": "image/jpeg",
}

const (
	opaqueMimeType = "application/octet-stream"
	// sandbox blocks script even if a document is rendered inline. Chrome
	// refuses to render a PDF under it, so a PDF goes without.
	fileContentSecurityPolicy = "sandbox"
)

// inlineSafeMimeType returns the normalized Content-Type for a stored mime
// type and whether the browser may render it.
func inlineSafeMimeType(mimeType string) (string, bool) {
	mediaType, params, err := mime.ParseMediaType(mimeType)
	if err != nil {
		return "", false
	}

	if alias, ok := mimeTypeAliases[mediaType]; ok {
		mediaType = alias
	}

	safe := inlineSafeMimeTypes[mediaType]
	for _, prefix := range inlineSafeMimePrefixes {
		if strings.HasPrefix(mediaType, prefix) {
			safe = true
		}
	}

	if !safe {
		return "", false
	}

	if formatted := mime.FormatMediaType(mediaType, params); formatted != "" {
		return formatted, true
	}

	return mediaType, true
}

// setFileHeaders sets Content-Type, Content-Disposition and CSP for a stored
// file. A type the browser must not render is always sent as an attachment,
// even on stream routes.
func setFileHeaders(h http.Header, mimeType, name string, attachment bool) {
	contentType, safe := inlineSafeMimeType(mimeType)
	if !safe {
		contentType = opaqueMimeType
		attachment = true
	}

	h.Set("Content-Type", contentType)

	if attachment {
		h.Set("Content-Disposition", fmt.Sprintf("attachment;  filename=\"%s\"", model.EncodeURIComponent(name)))
	}

	if !strings.HasPrefix(contentType, "application/pdf") {
		h.Set("Content-Security-Policy", fileContentSecurityPolicy)
	}
}
