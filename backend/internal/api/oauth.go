package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"anuragpradhan.dev/backend/internal/oauth"
)

// Authorizer is the MCP server's sign-in; *oauth.Server is one.
type Authorizer interface {
	Authorize(ctx context.Context, r oauth.AuthorizeRequest) (oauth.AuthorizeResult, error)
}

// EnableOAuth adds the admin route the site's sign-in page calls to check a
// request and, once the password checked out, get a code for it
// (frontend/src/pages/oauth/authorize.astro). Call after EnableAdmin; before
// or after Handler.
func (s *Server) EnableOAuth(a Authorizer) {
	s.admin.oauth = a
}

func (s *Server) adminAuthorize(c *gin.Context) {
	if s.admin.oauth == nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	var req oauth.AuthorizeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request", "error_description": "bad request: " + err.Error()})
		return
	}
	res, err := s.admin.oauth.Authorize(c.Request.Context(), req)
	var refused *oauth.AuthorizeError
	switch {
	case errors.As(err, &refused):
		c.JSON(http.StatusBadRequest, refused)
	case err != nil:
		internalError(c, "admin: oauth authorize", err)
	default:
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, res)
	}
}
