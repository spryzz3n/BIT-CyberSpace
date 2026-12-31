package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/G6kco/CyberSpace/internal/materials"
)

type materialHandler struct {
	service *materials.Service
	logger  *zap.Logger
}

// The student routes are not under /student: nginx keeps that prefix to the
// lab network, and students also study from elsewhere.
func registerMaterialRoutes(protected *gin.RouterGroup, handler *materialHandler) {
	student := protected.Group("/learning", requireRole("student"))
	student.GET("", handler.library)
	student.PUT("/materials/:materialID", handler.setCompleted)

	admin := protected.Group("/admin/learning", requireRole("admin"))
	admin.GET("", handler.all)
	admin.POST("/levels", handler.createLevel)
	admin.PUT("/levels/:levelID", handler.updateLevel)
	admin.DELETE("/levels/:levelID", handler.deleteLevel)
	admin.POST("/levels/:levelID/materials", handler.createMaterial)
	admin.PUT("/materials/:materialID", handler.updateMaterial)
	admin.DELETE("/materials/:materialID", handler.deleteMaterial)
}

func (h *materialHandler) library(c *gin.Context) {
	levels, err := h.service.Library(c.Request.Context(), actorOf(c).UserID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"levels": levels})
}

func (h *materialHandler) setCompleted(c *gin.Context) {
	id, ok := idParam(c, "materialID")
	if !ok {
		return
	}
	var in struct {
		Completed *bool `json:"completed"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.Completed == nil {
		badRequest(c, "Body must be {\"completed\": true or false}")
		return
	}
	if err := h.service.SetCompleted(c.Request.Context(), actorOf(c).UserID, id, *in.Completed); err != nil {
		h.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *materialHandler) all(c *gin.Context) { h.reply(c, http.StatusOK, nil) }

func (h *materialHandler) createLevel(c *gin.Context) {
	var in materials.LevelInput
	if !bindMaterial(c, &in) {
		return
	}
	h.reply(c, http.StatusCreated, h.service.CreateLevel(c.Request.Context(), actorOf(c), in))
}

func (h *materialHandler) updateLevel(c *gin.Context) {
	id, ok := idParam(c, "levelID")
	var in materials.LevelInput
	if !ok || !bindMaterial(c, &in) {
		return
	}
	h.reply(c, http.StatusOK, h.service.UpdateLevel(c.Request.Context(), actorOf(c), id, in))
}

func (h *materialHandler) deleteLevel(c *gin.Context) {
	if id, ok := idParam(c, "levelID"); ok {
		h.reply(c, http.StatusOK, h.service.DeleteLevel(c.Request.Context(), actorOf(c), id))
	}
}

func (h *materialHandler) createMaterial(c *gin.Context) {
	id, ok := idParam(c, "levelID")
	var in materials.MaterialInput
	if !ok || !bindMaterial(c, &in) {
		return
	}
	h.reply(c, http.StatusCreated, h.service.CreateMaterial(c.Request.Context(), actorOf(c), id, in))
}

func (h *materialHandler) updateMaterial(c *gin.Context) {
	id, ok := idParam(c, "materialID")
	var in materials.MaterialInput
	if !ok || !bindMaterial(c, &in) {
		return
	}
	h.reply(c, http.StatusOK, h.service.UpdateMaterial(c.Request.Context(), actorOf(c), id, in))
}

func (h *materialHandler) deleteMaterial(c *gin.Context) {
	if id, ok := idParam(c, "materialID"); ok {
		h.reply(c, http.StatusOK, h.service.DeleteMaterial(c.Request.Context(), actorOf(c), id))
	}
}

func bindMaterial(c *gin.Context, in any) bool {
	if err := c.ShouldBindJSON(in); err != nil {
		badRequest(c, "Body must be the level's or material's details")
		return false
	}
	return true
}

// reply answers a change with the whole library as it now stands.
func (h *materialHandler) reply(c *gin.Context, status int, err error) {
	var levels []materials.Level
	if err == nil {
		levels, err = h.service.All(c.Request.Context(), actorOf(c).UserID)
	}
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(status, gin.H{"levels": levels})
}

func (h *materialHandler) fail(c *gin.Context, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, materials.ErrInvalidInput):
		status, code = http.StatusBadRequest, "invalid_input"
	case errors.Is(err, materials.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, materials.ErrConflict):
		status, code = http.StatusConflict, "conflict"
	default:
		h.logger.Error("Learning material request failed", zap.String("path", c.FullPath()), zap.Error(err))
	}
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": materials.Message(err)})
}
