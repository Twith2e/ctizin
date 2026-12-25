package server

import (
	"civora/internal/config"
	"context"
	"net/http"
	"time"
)

func NewServer(ctx context.Context, cfg *config.Config) (*http.Server, error) {
	router, err := NewRouter(ctx, cfg)
	if err != nil {
		return nil, err
	}

	s := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  time.Second * 10,
		WriteTimeout: time.Second * 10,
	}
	return s, nil
}
