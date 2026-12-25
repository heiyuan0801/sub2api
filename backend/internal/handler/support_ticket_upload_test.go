package handler

import (
	"bytes"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSupportTicketUpload(t *testing.T) {
	var pngBytes bytes.Buffer
	require.NoError(t, png.Encode(&pngBytes, image.NewNRGBA(image.Rect(0, 0, 24, 12))))

	t.Run("image only with canonical format", func(t *testing.T) {
		var saved service.NewSupportTicket
		res := testSupportTicketMulti(t, true, map[string]string{"subject": "Screenshot", "use_ai": "true", "use_routing": "true"}, [][]byte{pngBytes.Bytes()}, &saved)
		require.Equal(t, http.StatusOK, res.Code)
		require.Equal(t, "Screenshot", saved.Subject)
		require.True(t, saved.UseAI)
		require.True(t, saved.UseRouting)
		require.Empty(t, saved.Body)
		require.Len(t, saved.Images, 1)
		expected := service.SupportTicketAttachment{
			FileName: "截图.png", ContentType: "image/png", Size: pngBytes.Len(), Width: 24, Height: 12,
		}
		require.Equal(t, expected, saved.Images[0].SupportTicketAttachment)
		require.Equal(t, pngBytes.Bytes(), saved.Images[0].Data)
	})
	t.Run("keeps multiline error formatting in JSON and multipart", func(t *testing.T) {
		const stack = "  HTTP 502\n\tat main.go:42\n"
		var saved service.NewSupportTicket
		res := testSupportTicketMulti(t, false, map[string]string{"body": stack}, [][]byte{pngBytes.Bytes()}, &saved)
		require.Equal(t, http.StatusOK, res.Code)
		require.Equal(t, stack, saved.Body)
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"body":"  HTTP 502\n\tat main.go:42\n"}`))
		req.Header.Set("Content-Type", "application/json")
		require.Equal(t, http.StatusOK, runTicketUploadTest(req, false, &saved).Code)
		require.Equal(t, stack, saved.Body)
		require.Empty(t, saved.Images)
	})
	t.Run("rejects active files and upload limits", func(t *testing.T) {
		var saved service.NewSupportTicket
		inputs := []struct {
			images [][]byte
			status int
		}{
			{nil, http.StatusBadRequest},
			{[][]byte{[]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)}, http.StatusBadRequest},
			{[][]byte{make([]byte, supportImageBytes+1)}, http.StatusRequestEntityTooLarge},
			{[][]byte{pngBytes.Bytes(), pngBytes.Bytes(), pngBytes.Bytes(), pngBytes.Bytes(), pngBytes.Bytes()}, http.StatusBadRequest},
		}
		for _, input := range inputs {
			res := testSupportTicketMulti(t, false, nil, input.images, &saved)
			require.Equal(t, input.status, res.Code, res.Body.String())
			require.Empty(t, saved.Images)
		}
	})
}

func testSupportTicketMulti(t *testing.T, create bool, fields map[string]string, images [][]byte, saved *service.NewSupportTicket) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for name, value := range fields {
		require.NoError(t, w.WriteField(name, value))
	}
	for _, data := range images {
		part, err := w.CreateFormFile("images", `C:\fakepath\截图.svg`)
		require.NoError(t, err)
		_, err = part.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return runTicketUploadTest(req, create, saved)
}

func runTicketUploadTest(req *http.Request, create bool, saved *service.NewSupportTicket) *httptest.ResponseRecorder {
	result := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(result)
	c.Request = req
	var input service.NewSupportTicket
	if bindSupportTicketInput(c, &input, create) {
		*saved = input
		c.Status(http.StatusOK)
		c.Writer.WriteHeaderNow()
	}
	return result
}
