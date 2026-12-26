package httpapi

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/builds"
)

type buildHandler struct {
	service *builds.Service
	logger  *zap.Logger
}

func registerBuildRoutes(protected *gin.RouterGroup, handler *buildHandler) {
	admin := protected.Group("/admin/lab-builds", requireRole("admin"))
	admin.GET("", handler.list)
	admin.POST("", handler.create)
	admin.GET("/:buildID", handler.get)
	admin.POST("/:buildID/retry", handler.retry)
	admin.DELETE("/:buildID", handler.delete)
}

func (h *buildHandler) list(c *gin.Context) {
	list, err := h.service.List(c.Request.Context())
	h.respond(c, http.StatusOK, list, err)
}

func (h *buildHandler) get(c *gin.Context) {
	id, ok := idParam(c, "buildID")
	if !ok {
		return
	}
	build, err := h.service.Get(c.Request.Context(), id)
	h.respond(c, http.StatusOK, build, err)
}

// create streams the multipart field "file", a .zip, to disk. The image name
// is in the query, so it is known before the file arrives.
func (h *buildHandler) create(c *gin.Context) {
	controller := http.NewResponseController(c.Writer)
	_ = controller.SetReadDeadline(time.Now().Add(uploadWindow))
	_ = controller.SetWriteDeadline(time.Now().Add(uploadWindow + time.Minute))
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.service.MaxArchiveBytes()+1<<20)

	const expected = "Send the archive as multipart/form-data in the field \"file\""
	reader, err := c.Request.MultipartReader()
	if err != nil {
		badRequest(c, expected)
		return
	}
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			badRequest(c, expected)
			return
		}
		if err != nil {
			h.respond(c, 0, nil, err)
			return
		}
		if part.FormName() != "file" || part.FileName() == "" {
			_ = part.Close()
			continue
		}
		build, err := h.service.Create(c.Request.Context(), actorOf(c), c.Query("name"), part)
		_ = part.Close()
		h.respond(c, http.StatusCreated, build, err)
		return
	}
}

func (h *buildHandler) retry(c *gin.Context) {
	id, ok := idParam(c, "buildID")
	if !ok {
		return
	}
	build, err := h.service.Retry(c.Request.Context(), actorOf(c), id)
	h.respond(c, http.StatusOK, build, err)
}

func (h *buildHandler) delete(c *gin.Context) {
	id, ok := idParam(c, "buildID")
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), actorOf(c), id); err != nil {
		h.respond(c, 0, nil, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// respond answers with body, or maps a build error to a response. Unknown
// errors are logged and reported generically.
func (h *buildHandler) respond(c *gin.Context, status int, body any, err error) {
	if err == nil {
		c.JSON(status, body)
		return
	}
	code := "internal_error"
	status = http.StatusInternalServerError
	var tooLarge *http.MaxBytesError
	switch {
	case errors.Is(err, builds.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, builds.ErrInvalidInput):
		status, code = http.StatusBadRequest, "invalid_input"
	case errors.Is(err, builds.ErrTooLarge), errors.As(err, &tooLarge):
		status, code = http.StatusRequestEntityTooLarge, "file_too_large"
		err = builds.ErrTooLarge
	case errors.Is(err, builds.ErrUnavailable):
		status, code = http.StatusServiceUnavailable, "builds_unavailable"
	case errors.Is(err, builds.ErrInUse):
		status, code = http.StatusConflict, "image_in_use"
	case errors.Is(err, builds.ErrRunning):
		status, code = http.StatusConflict, "build_running"
	case errors.Is(err, builds.ErrNotFailed):
		status, code = http.StatusConflict, "build_not_failed"
	default:
		h.logger.Error("Image build request failed", zap.String("path", c.FullPath()), zap.Error(err))
	}
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": builds.Message(err)})
}
