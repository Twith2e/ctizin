package server

import (
	"civora/internal/config"
	"civora/internal/database"
	"civora/internal/modules/elections"
	"civora/internal/modules/offices"
	"civora/internal/modules/people"
	"civora/internal/modules/review"
	"civora/internal/modules/search"
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func NewRouter(ctx context.Context, cfg *config.Config) (*gin.Engine, error) {
	db, err := connectPostgresWithRetries(ctx, cfg.ConnStr, 5, time.Second)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	r := gin.Default()

	r.HEAD("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	v1 := r.Group("/api/v1")
	offices.NewHandler(offices.NewPostgres(db)).Register(v1)
	elections.NewHandler(elections.NewPostgres(db)).Register(v1)
	people.NewHandler(people.NewPostgres(db)).Register(v1)
	search.NewHandler(search.NewPostgres(db)).Register(v1)
	review.NewHandler(review.NewPostgres(db)).Register(v1)

	return r, nil
}

func connectPostgresWithRetries(ctx context.Context, dsn string, attempts int, baseDelay time.Duration) (*sql.DB, error) {
	if attempts <= 0 {
		attempts = 1
	}

	if baseDelay <= 0 {
		baseDelay = time.Second
	}

	var lastErr error

	for attempt := 1; attempt <= attempts; attempt++ {
		db, err := database.NewPostgresDB(ctx, dsn)
		if err == nil {
			return db, nil
		}

		lastErr = err
		if attempt == attempts {
			break
		}

		delay := baseDelay * time.Duration(attempt)
		log.Printf("database connection attempt %d/%d failed: %v (retrying in %s)", attempt, attempts, err, delay)
		time.Sleep(delay)
	}

	return nil, fmt.Errorf("database connection failed after %d attempts: %w", attempts, lastErr)

}
