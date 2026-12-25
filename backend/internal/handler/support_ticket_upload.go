package handler

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"unicode"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	_ "golang.org/x/image/webp"
)

const (
	supportImageLimit     = 4
	supportImageBytes     = 5 << 20
	supportUploadBytes    = supportImageLimit*supportImageBytes + 512<<10
	supportTextFieldBytes = 32 << 10
	supportImageMaxPixels = 24_000_000
	supportImageMaxSide   = 16_384
)

var (
	errSupportUploadTooLarge = errors.New("ticket upload too large")
	errSupportUploadInvalid  = errors.New("invalid ticket upload")
	errSupportImageCount     = errors.New("too many ticket images")
	errSupportImageFormat    = errors.New("invalid ticket image format")
	errSupportImageSize      = errors.New("invalid ticket image dimensions")
)

func bindSupportTicketInput(c *gin.Context, input *service.NewSupportTicket, create bool) bool {
	contentType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if contentType == "multipart/form-data" {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, supportUploadBytes)
		if c.Request.ContentLength > supportUploadBytes {
			writeSupportUploadError(c, errSupportUploadTooLarge)
			return false
		}
		reader, err := c.Request.MultipartReader()
		if err == nil {
			err = readSupportTicketParts(reader, input, create)
		}
		if err != nil {
			writeSupportUploadError(c, err)
			return false
		}
	} else {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 96<<10)
		if err := c.ShouldBindJSON(input); err != nil {
			writeSupportUploadError(c, err)
			return false
		}
	}

	// Preserve the original line breaks and indentation of pasted logs.
	if strings.TrimSpace(input.Body) == "" {
		input.Body = ""
	}
	if !validTicketText(input.Body, 0, 6000) {
		response.BadRequest(c, "Messages may contain at most 6000 characters")
		return false
	}
	if input.Body == "" && len(input.Images) == 0 {
		response.BadRequest(c, "Enter a message or attach an image")
		return false
	}
	return true
}

func readSupportTicketParts(reader *multipart.Reader, input *service.NewSupportTicket, create bool) error {
	var useAI, useRouting string
	fields := map[string]*string{"body": &input.Body}
	if create {
		fields["subject"] = &input.Subject
		fields["request_id"] = &input.RequestID
		fields["use_ai"] = &useAI
		fields["use_routing"] = &useRouting
	}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			input.UseAI = useAI == "true"
			input.UseRouting = useRouting == "true"
			return nil
		}
		if err != nil {
			return err
		}
		field := part.FormName()
		filename := part.FileName()
		if field == "images" && filename != "" {
			if len(input.Images) >= supportImageLimit {
				return errSupportImageCount
			}
			data, err := readSupportTicketPart(part, supportImageBytes)
			if err != nil {
				return err
			}
			photo, err := parseSupportTicketImage(filename, data)
			if err != nil {
				return err
			}
			input.Images = append(input.Images, photo)
			continue
		}
		target, ok := fields[field]
		if !ok || filename != "" {
			return errSupportUploadInvalid
		}
		data, err := readSupportTicketPart(part, supportTextFieldBytes)
		if err != nil {
			return err
		}
		*target = string(data)
		delete(fields, field)
	}
}

func readSupportTicketPart(part io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(part, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errSupportUploadTooLarge
	}
	return data, nil
}

func parseSupportTicketImage(filename string, data []byte) (service.SupportTicketImage, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return service.SupportTicketImage{}, errSupportImageFormat
	}
	var contentType, extension string
	switch format {
	case "png", "gif", "webp":
		contentType, extension = "image/"+format, "."+format
	case "jpeg":
		contentType, extension = "image/jpeg", ".jpg"
	default:
		return service.SupportTicketImage{}, errSupportImageFormat
	}
	if config.Width < 1 || config.Height < 1 || config.Width > supportImageMaxSide || config.Height > supportImageMaxSide ||
		int64(config.Width)*int64(config.Height) > supportImageMaxPixels {
		return service.SupportTicketImage{}, errSupportImageSize
	}
	return service.SupportTicketImage{
		SupportTicketAttachment: service.SupportTicketAttachment{
			FileName:    supportTicketImageFilename(filename, extension),
			ContentType: contentType,
			Size:        len(data),
			Width:       config.Width,
			Height:      config.Height,
		},
		Data: data,
	}, nil
}

func supportTicketImageFilename(filename, extension string) string {
	filename = path.Base(strings.ReplaceAll(filename, `\`, "/"))
	filename = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, filename)
	originalExtension := path.Ext(filename)
	if extension == ".jpg" && strings.EqualFold(originalExtension, ".jpeg") {
		extension = ".jpeg"
	}
	base := strings.Trim(filename[:len(filename)-len(originalExtension)], " .")
	if base == "" || base == "/" {
		base = "image"
	}
	name := []rune(base)
	if len(name) > 180-len(extension) {
		name = name[:180-len(extension)]
	}
	return string(name) + extension
}

func writeSupportUploadError(c *gin.Context, err error) {
	var maxBytesError *http.MaxBytesError
	switch {
	case errors.Is(err, errSupportUploadTooLarge), errors.As(err, &maxBytesError):
		response.Error(c, http.StatusRequestEntityTooLarge, "The attachment or request exceeds the upload limit (5 MiB per image)")
	case errors.Is(err, errSupportImageCount):
		response.BadRequest(c, "Attach no more than 4 images per message")
	case errors.Is(err, errSupportImageFormat):
		response.BadRequest(c, "Attach a valid PNG, JPEG, WebP or GIF image")
	case errors.Is(err, errSupportImageSize):
		response.BadRequest(c, "The image dimensions exceed the upload limit")
	default:
		response.BadRequest(c, "Invalid ticket request")
	}
}
