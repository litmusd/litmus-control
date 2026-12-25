package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"git.tryst.online/potato/litmus-controller/internal/engine/pb"
	"github.com/gin-gonic/gin"
)

type point[T float64 | int32] struct {
	X *T `json:"x"`
	Y *T `json:"y"`
	Z *T `json:"z"`
}

func (p point[T]) valid() bool             { return p.X != nil && p.Y != nil && p.Z != nil }
func wirePoint(p point[float64]) *pb.Point { return &pb.Point{X: *p.X, Y: *p.Y, Z: *p.Z} }

func parse(r io.Reader, v any) bool {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}

func decode(c *gin.Context, v any) bool {
	if !parse(c.Request.Body, v) {
		invalid(c, "invalid JSON request")
		return false
	}
	return true
}

func operation(kind string, params json.RawMessage) *pb.Start {
	r := bytes.NewReader(params)
	switch kind {
	case "wait":
		var p struct {
			Ticks uint32 `json:"ticks"`
		}
		if parse(r, &p) && p.Ticks >= 1 && p.Ticks <= 1200 {
			return &pb.Start{Operation: &pb.Start_WaitTicks{WaitTicks: p.Ticks}}
		}
	case "scan":
		var p struct {
			Mode string `json:"mode"`
		}
		if parse(r, &p) && (p.Mode == "ground" || p.Mode == "horizon" || p.Mode == "surroundings") {
			return &pb.Start{Operation: &pb.Start_Scan{Scan: p.Mode}}
		}
	case "look_at":
		var p point[float64]
		if parse(r, &p) && p.valid() {
			return &pb.Start{Operation: &pb.Start_LookAt{LookAt: wirePoint(p)}}
		}
	case "move_to":
		var p struct {
			point[int32]
			AllowWater bool `json:"allow_water"`
		}
		if parse(r, &p) && p.valid() {
			return &pb.Start{Operation: &pb.Start_MoveTo{MoveTo: &pb.MoveTo{X: *p.X, Y: *p.Y, Z: *p.Z, AllowWater: p.AllowWater}}}
		}
	}
	return nil
}

func (a api) start(c *gin.Context) {
	var body struct {
		Type   string          `json:"type"`
		Params json.RawMessage `json:"params"`
	}
	if !decode(c, &body) {
		return
	}
	req := operation(body.Type, body.Params)
	if req == nil {
		invalid(c, "invalid operation type or parameters")
		return
	}
	req.Target = a.target(c)
	if req.Target == nil {
		return
	}
	id, err := a.client.Start(c.Request.Context(), req)
	if !failed(c, err) {
		c.JSON(http.StatusAccepted, gin.H{"execution_id": id, "status": "started"})
	}
}

func (a api) cancel(c *gin.Context) {
	exec, err := strconv.ParseUint(c.Param("execId"), 10, 64)
	if err != nil || exec == 0 {
		invalid(c, "invalid execution id")
		return
	}
	if t := a.target(c); t != nil && !failed(c, a.client.Cancel(c.Request.Context(), t, exec)) {
		c.JSON(200, gin.H{"execution_id": exec, "status": "cancelled"})
	}
}
