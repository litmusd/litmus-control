package server

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strconv"

	"git.tryst.online/potato/litmus-controller/internal/engine"
	"github.com/gin-gonic/gin"
)

type api struct{ client *engine.Client }

// NewRouter protects every controller route except the Go process health probe.
func NewRouter(client *engine.Client, token string) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "litmus-controller"})
	})
	v1 := r.Group("/api/v1", func(c *gin.Context) {
		if token == "" || subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte("Bearer "+token)) != 1 {
			c.Header("WWW-Authenticate", "Bearer")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	})
	a := api{client}
	v1.GET("/engine", a.info)
	v1.GET("/bots", a.list)
	v1.POST("/bots", a.spawn)
	v1.GET("/bots/:id", a.bot)
	v1.DELETE("/bots/:id", a.despawn)
	v1.POST("/bots/:id/respawn", a.respawn)
	v1.GET("/bots/:id/observation", a.observation)
	v1.POST("/bots/:id/operations", a.start)
	v1.DELETE("/bots/:id/operations/:execId", a.cancel)
	v1.GET("/events", a.events)
	return r
}

func invalid(c *gin.Context, message string) {
	c.JSON(http.StatusBadRequest, gin.H{"error": "invalid", "message": message})
}

func failed(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	var remote *engine.Error
	if errors.As(err, &remote) {
		status := map[string]int{"invalid": 400, "not_found": 404, "conflict": 409, "rejected": 422}[remote.Code]
		if status == 0 {
			status = 502
		}
		c.JSON(status, gin.H{"error": remote.Code, "message": remote.Message})
	} else {
		c.JSON(http.StatusBadGateway, gin.H{"error": "engine unavailable"})
	}
	return true
}

func botID(c *gin.Context) (uint32, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		invalid(c, "invalid bot id")
		return 0, false
	}
	return uint32(id), true
}
