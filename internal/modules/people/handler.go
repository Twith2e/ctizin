package people

import (
	"ctizin/internal/response"
	"errors"
	"log"

	"github.com/gin-gonic/gin"
)

type Handler struct{ repo Repository }

func NewHandler(repo Repository) *Handler { return &Handler{repo: repo} }

func (h *Handler) Register(r gin.IRouter) {
	r.GET("/people/:slug", h.get)
}

func (h *Handler) get(c *gin.Context) {
	p, err := h.repo.Profile(c.Request.Context(), c.Param("slug"))
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, "person not found")
	case err != nil:
		log.Printf("people: %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		response.Internal(c)
	default:
		response.OK(c, p)
	}
}
