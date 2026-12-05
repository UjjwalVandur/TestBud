package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/UjjwalVandur/TestBud/internal/observability"
)

func TestRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID())
	r.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, observability.RequestID(c.Request.Context()))
	})

	cases := []struct {
		name, incoming string
		keep           bool
	}{
		{"generated when absent", "", false},
		{"reused when valid", "abc-123.DEF_4", true},
		{"replaced when unsafe", "bad id\nwith newline", false},
		{"replaced when too long", string(make([]byte, 65)), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.incoming != "" {
				req.Header.Set(RequestIDHeader, tc.incoming)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			got := w.Header().Get(RequestIDHeader)
			if got == "" || w.Body.String() != got {
				t.Fatalf("header %q, context %q: want equal and non-empty", got, w.Body.String())
			}
			if tc.keep != (got == tc.incoming) {
				t.Fatalf("incoming %q -> %q, keep=%v", tc.incoming, got, tc.keep)
			}
		})
	}
}
