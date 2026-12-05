package invoice

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"mime"
	"strings"
)

var ErrPDFUnavailable = errors.New("invoice PDF is unavailable, try the original file")

var downloadExtensions = map[string]string{
	"application/pdf": ".pdf",
	"application/ofd": ".ofd",
	"application/zip": ".zip",
	"application/xml": ".xml",
	"text/xml":        ".xml",
	"image/png":       ".png",
	"image/jpeg":      ".jpg",
}

func makeDownload(orderID, format, declaredType string, data []byte) (*DownloadResult, error) {
	mediaType := ""
	if declaredType != "" {
		var err error
		mediaType, _, err = mime.ParseMediaType(declaredType)
		if err != nil {
			return nil, errors.New("invalid invoice attachment content type")
		}
	}
	if mediaType == "" || mediaType == "application/octet-stream" {
		mediaType = detectFileType(data)
	}
	if format == "pdf" && mediaType != "application/pdf" {
		return nil, ErrPDFUnavailable
	}
	extension := downloadExtensions[mediaType]
	if extension == "" || !matchesFileType(mediaType, data) {
		return nil, errors.New("invalid or unsupported invoice attachment content")
	}
	return &DownloadResult{
		ContentType:        mediaType,
		ContentDisposition: mime.FormatMediaType("attachment", map[string]string{"filename": orderID + extension}),
		Data:               data,
	}, nil
}

func detectFileType(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")):
		return "application/pdf"
	case bytes.HasPrefix(data, []byte("PK\x03\x04")), bytes.HasPrefix(data, []byte("PK\x05\x06")):
		return "application/zip"
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		return "image/jpeg"
	case bytes.HasPrefix(bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))), []byte("<")):
		return "application/xml"
	default:
		return ""
	}
}

func matchesFileType(mediaType string, data []byte) bool {
	switch mediaType {
	case "application/xml", "text/xml":
		return isSafeXML(data)
	case "application/ofd":
		return detectFileType(data) == "application/zip"
	default:
		return detectFileType(data) == mediaType
	}
}

func isSafeXML(data []byte) bool {
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	var depth int
	var foundRoot bool
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return foundRoot && depth == 0
		}
		if err != nil {
			return false
		}
		switch token := token.(type) {
		case xml.StartElement:
			if depth == 0 && foundRoot {
				return false
			}
			switch strings.ToLower(token.Name.Local) {
			case "html", "svg", "script", "iframe":
				return false
			}
			if token.Name.Space == "http://www.w3.org/2000/svg" || token.Name.Space == "http://www.w3.org/1999/xhtml" {
				return false
			}
			depth++
			foundRoot = true
		case xml.EndElement:
			depth--
		case xml.ProcInst:
			if token.Target != "xml" || foundRoot {
				return false
			}
		case xml.Directive:
			return false
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(token)) != 0 {
				return false
			}
		}
	}
}
