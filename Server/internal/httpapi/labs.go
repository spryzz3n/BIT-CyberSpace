package httpapi

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/labs"
)

// logDownloadWindow is how long sending one saved log may take.
const logDownloadWindow = 5 * time.Minute

type labHandler struct {
	monitor *labs.Monitor
	logger  *zap.Logger
}

func registerLabRoutes(protected *gin.RouterGroup, handler *labHandler) {
	admin := protected.Group("/admin/labs", requireRole("admin"))
	admin.GET("", handler.list)
	admin.GET("/:labID/output", handler.output)
	admin.GET("/:labID/log", handler.download)

	logs := protected.Group("/admin/logs", requireRole("admin"))
	logs.GET("", handler.attempts)
	logs.GET("/:attemptID", handler.attempt)
}

func (h *labHandler) list(c *gin.Context) {
	records, err := h.monitor.List(c.Request.Context(), c.Query("search"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"labs": records})
}

func (h *labHandler) output(c *gin.Context) {
	id, ok := idParam(c, "labID")
	if !ok {
		return
	}
	output, err := h.monitor.Output(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	// Output may hold flags and student input.
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, output)
}

// download sends a lab's whole saved log as a text file. The page names it.
func (h *labHandler) download(c *gin.Context) {
	id, ok := idParam(c, "labID")
	if !ok {
		return
	}
	err := h.monitor.WriteLog(id, func() io.Writer {
		_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(logDownloadWindow))
		c.Header("Content-Type", "text/plain; charset=utf-8")
		c.Header("Content-Disposition", "attachment")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Cache-Control", "no-store")
		return c.Writer
	})
	switch {
	case err == nil:
	case c.Writer.Written():
		h.logger.Error("Sending a lab log failed", zap.Uint64("lab", id), zap.Error(err))
		c.Abort()
	default:
		c.Writer.Header().Del("Content-Disposition")
		h.fail(c, err)
	}
}

func (h *labHandler) attempts(c *gin.Context) {
	attempts, err := h.monitor.Attempts(c.Request.Context(), c.Query("search"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"attempts": attempts})
}

func (h *labHandler) attempt(c *gin.Context) {
	id, ok := idParam(c, "attemptID")
	if !ok {
		return
	}
	attempt, err := h.monitor.Attempt(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, attempt)
}

func (h *labHandler) fail(c *gin.Context, err error) {
	if errors.Is(err, labs.ErrNotFound) {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"code": "not_found", "message": "This lab or attempt has no record."})
		return
	}
	h.logger.Error("Lab request failed", zap.String("path", c.FullPath()), zap.Error(err))
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "The lab's data could not be read."})
}
