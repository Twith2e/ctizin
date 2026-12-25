package review

import (
	"civora/internal/response"
	"log"

	"github.com/gin-gonic/gin"
)

type Handler struct{ repo Repository }

func NewHandler(repo Repository) *Handler { return &Handler{repo: repo} }

func (h *Handler) Register(r gin.IRouter) { r.GET("/review", h.get) }

// get answers GET /review: what the archive still needs checked.
func (h *Handler) get(c *gin.Context) {
	res, err := h.repo.Review(c.Request.Context())
	if err != nil {
		log.Printf("review: %v", err)
		response.Internal(c)
		return
	}
	response.OK(c, res)
}
