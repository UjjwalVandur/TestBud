package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestReady(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name  string
		ready func(context.Context) error
		want  int
	}{
		{"no check configured", nil, http.StatusOK},
		{"database reachable", func(context.Context) error { return nil }, http.StatusOK},
		{"database down", func(context.Context) error { return errors.New("dial tcp: refused") }, http.StatusServiceUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.GET("/ready", NewHealthHandler(tc.ready).Ready)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ready", nil))
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
			if tc.want != http.StatusOK && w.Body.String() != `{"status":"unavailable"}` {
				t.Fatalf("body leaks details: %s", w.Body.String())
			}
		})
	}
}
