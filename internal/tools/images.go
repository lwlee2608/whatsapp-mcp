package tools

import (
	"io"
	"net/http"
	"os"
)

const maxImageBytes = 3 << 20

var imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

func inlineImage(path string) ([]byte, string) {
	f, err := os.Open(path)
	if err != nil {
		return nil, ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
	if err != nil || len(data) > maxImageBytes {
		return nil, ""
	}
	mime := http.DetectContentType(data)
	if !imageTypes[mime] {
		return nil, ""
	}
	return data, mime
}
