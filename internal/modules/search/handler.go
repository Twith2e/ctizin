package search

import (
	"ctizin/internal/response"
	"log"
	"strings"

	"github.com/gin-gonic/gin"
)

type Handler struct{ repo Repository }

func NewHandler(repo Repository) *Handler { return &Handler{repo: repo} }

func (h *Handler) Register(r gin.IRouter) { r.GET("/search", h.search) }

// search answers GET /search?q=sanwo.
func (h *Handler) search(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	tokens, ok := Tokens(q)
	if !ok {
		response.BadRequest(c, "q needs at least two letters or digits")
		return
	}
	res, err := h.repo.Search(c.Request.Context(), tokens)
	if err != nil {
		log.Printf("search: %v", err)
		response.Internal(c)
		return
	}
	res.Query = q
	response.OK(c, res)
}
