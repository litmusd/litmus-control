package server

import (
	"encoding/json"
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestProtectedRoutesAndValidation(t *testing.T) {
	r := NewRouter(nil, "test")
	if len(r.Routes()) != 11 {
		t.Fatal(r.Routes())
	}
	for _, route := range r.Routes() {
		if route.Path == "/healthz" {
			continue
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(route.Method, route.Path, nil))
		if w.Code != 401 {
			t.Errorf("%s %s: %d", route.Method, route.Path, w.Code)
		}
	}
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/bots/not-an-id", ""}, {"GET", "/events?bot_id=-1", ""},
		{"POST", "/bots", `{"name":"Alice","position":{"x":0,"z":0}}`},
		{"POST", "/bots/1/operations", `{"type":"wait","params":{"ticks":20}} {}`},
		{"DELETE", "/bots/1/operations/0", ""},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, "/api/v1"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer test")
		r.ServeHTTP(w, req)
		if w.Code != 400 {
			t.Errorf("%s: %d", tc.path, w.Code)
		}
	}
}

func TestOperationParameters(t *testing.T) {
	for _, tc := range []struct {
		kind, params string
		ok           bool
	}{
		{"wait", `{"ticks":1200}`, true}, {"wait", `{"ticks":1201}`, false}, {"wait", `{"ticks":0}`, false},
		{"scan", `{"mode":"surroundings"}`, true}, {"scan", `{"mode":"typo"}`, false},
		{"look_at", `{"x":0,"y":0,"z":1.25}`, true}, {"look_at", `{"y":0,"z":1}`, false},
		{"move_to", `{"x":0,"y":64,"z":-1,"allow_water":true}`, true},
		{"move_to", `{"x":0.5,"y":64,"z":-1}`, false}, {"move_to", `{"x":0,"y":64,"z":-1,"allow_break":true}`, false},
		{"reset", `{}`, false},
	} {
		op := operation(tc.kind, []byte(tc.params))
		if (op != nil) != tc.ok {
			t.Errorf("%s %s", tc.kind, tc.params)
		}
		if tc.ok && tc.kind == "move_to" && (!op.GetMoveTo().AllowWater || op.GetMoveTo().Z != -1) {
			t.Error(op)
		}
	}
}

func TestHealthz(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	NewRouter(nil, "test").ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	contentType := w.Header().Get("Content-Type")
	if typ, _, err := mime.ParseMediaType(contentType); err != nil || typ != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", contentType)
	}
	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" || body["service"] != "litmus-controller" {
		t.Errorf("unexpected health response: %v", body)
	}
}
