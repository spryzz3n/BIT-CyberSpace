package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/labs"
)

type labHandler struct {
	monitor *labs.Monitor
	logger  *zap.Logger
}

func registerLabRoutes(protected *gin.RouterGroup, handler *labHandler) {
	admin := protected.Group("/admin/labs", requireRole("admin"))
	admin.GET("", handler.list)
	admin.GET("/:labID/output", handler.output)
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

func (h *labHandler) fail(c *gin.Context, err error) {
	if errors.Is(err, labs.ErrNotFound) {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"code": "not_found", "message": "This lab does not exist."})
		return
	}
	h.logger.Error("Lab request failed", zap.String("path", c.FullPath()), zap.Error(err))
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "The lab's data could not be read."})
}
