package offices

import (
	"civora/internal/response"
	"errors"
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

type Handler struct{ repo Repository }

func NewHandler(repo Repository) *Handler { return &Handler{repo: repo} }

func (h *Handler) Register(r gin.IRouter) {
	r.GET("/offices", h.list)
	g := r.Group("/offices/:slug")
	g.GET("", h.get)
	g.GET("/holder", h.holder)
	g.GET("/terms", h.terms)
}

func (h *Handler) list(c *gin.Context) {
	os, err := h.repo.List(c.Request.Context())
	if h.failed(c, err) {
		return
	}
	response.OK(c, os)
}

func (h *Handler) get(c *gin.Context) {
	o, err := h.repo.FindBySlug(c.Request.Context(), c.Param("slug"))
	if h.failed(c, err) {
		return
	}
	response.OK(c, o)
}

// holder answers "who held this office on ?on=YYYY-MM-DD" (default: today).
func (h *Handler) holder(c *gin.Context) {
	on := c.Query("on")
	if on == "" {
		on = time.Now().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", on); err != nil {
		response.BadRequest(c, "on must be a date like 2012-01-01")
		return
	}
	t, err := h.repo.HolderOn(c.Request.Context(), c.Param("slug"), on)
	if errors.Is(err, ErrNotFound) {
		response.NotFound(c, "no published holder of this office on "+on)
		return
	}
	if h.failed(c, err) {
		return
	}
	response.OK(c, t)
}

func (h *Handler) terms(c *gin.Context) {
	// Distinguish "no such office" from "office with no published terms".
	if _, err := h.repo.FindBySlug(c.Request.Context(), c.Param("slug")); h.failed(c, err) {
		return
	}
	ts, err := h.repo.Terms(c.Request.Context(), c.Param("slug"))
	if h.failed(c, err) {
		return
	}
	response.OK(c, ts)
}

// failed writes an error response and reports true if err is not nil.
func (h *Handler) failed(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, "office not found")
	default:
		log.Printf("offices: %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		response.Internal(c)
	}
	return true
}
