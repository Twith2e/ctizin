package elections

import (
	"civora/internal/response"
	"errors"
	"log"
	"strconv"

	"github.com/gin-gonic/gin"
)

type Handler struct{ repo Repository }

func NewHandler(repo Repository) *Handler { return &Handler{repo: repo} }

func (h *Handler) Register(r gin.IRouter) {
	g := r.Group("/elections")
	g.GET("", h.list)
	g.GET("/:slug", h.get)
}

func (h *Handler) get(c *gin.Context) {
	e, err := h.repo.FindBySlug(c.Request.Context(), c.Param("slug"))
	if errors.Is(err, ErrNotFound) {
		response.NotFound(c, "election not found")
		return
	}
	if err != nil {
		h.internal(c, err)
		return
	}
	response.OK(c, e)
}

// list supports ?office=governor-lagos and ?cycle=2007.
func (h *Handler) list(c *gin.Context) {
	f := Filter{OfficeSlug: c.Query("office")}
	if v := c.Query("cycle"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			response.BadRequest(c, "cycle must be a year like 2007")
			return
		}
		f.Cycle = n
	}
	es, err := h.repo.List(c.Request.Context(), f)
	if err != nil {
		h.internal(c, err)
		return
	}
	response.OK(c, es)
}

func (h *Handler) internal(c *gin.Context, err error) {
	log.Printf("elections: %s %s: %v", c.Request.Method, c.Request.URL.RequestURI(), err)
	response.Internal(c)
}
