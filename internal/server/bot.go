package server

import (
	"net/http"

	"git.tryst.online/potato/litmus-controller/internal/engine/pb"
	"github.com/gin-gonic/gin"
)

func (a api) info(c *gin.Context) {
	i, err := a.client.Info(c.Request.Context())
	if failed(c, err) {
		return
	}
	c.JSON(200, gin.H{"version": i.Version, "workers": i.Workers, "bot_count": i.BotCount, "capabilities": i.Capabilities})
}

func botView(b *pb.Bot) gin.H {
	return gin.H{
		"id": b.Target.BotId, "name": b.Name, "observed": b.Observed, "alive": b.Alive,
		"server_tick": b.ServerTick, "active_reflex": b.ActiveReflex, "navigation_blocked": b.NavigationBlocked,
		"current_operation": b.CurrentOperation, "last_result": b.LastResult,
	}
}

func (a api) list(c *gin.Context) {
	bots, err := a.client.Bots(c.Request.Context())
	if failed(c, err) {
		return
	}
	out := make([]gin.H, 0, len(bots))
	for _, b := range bots {
		out = append(out, botView(b))
	}
	c.JSON(200, gin.H{"bots": out})
}

func (a api) bot(c *gin.Context) {
	id, ok := botID(c)
	if !ok {
		return
	}
	b, err := a.client.Bot(c.Request.Context(), id)
	if !failed(c, err) {
		c.JSON(200, botView(b))
	}
}

// Immediate HTTP commands use the actor's current target. A future planner must
// pass its original observation's target directly to the engine client instead.
func (a api) target(c *gin.Context) *pb.Target {
	id, ok := botID(c)
	if !ok {
		return nil
	}
	b, err := a.client.Bot(c.Request.Context(), id)
	if failed(c, err) {
		return nil
	}
	return b.Target
}

func (a api) spawn(c *gin.Context) {
	var body struct {
		Name      string         `json:"name"`
		Position  point[float64] `json:"position"`
		Dimension string         `json:"dimension"`
		Yaw       float32        `json:"yaw"`
		Pitch     float32        `json:"pitch"`
	}
	if !decode(c, &body) {
		return
	}
	if body.Name == "" || !body.Position.valid() {
		invalid(c, "name and position x/y/z required")
		return
	}
	b, err := a.client.Spawn(c.Request.Context(), &pb.Spawn{
		Name: body.Name, Position: wirePoint(body.Position), Dimension: body.Dimension,
		Yaw: body.Yaw, Pitch: body.Pitch,
	})
	if !failed(c, err) {
		c.JSON(http.StatusCreated, botView(b))
	}
}

func (a api) despawn(c *gin.Context) {
	if t := a.target(c); t != nil && !failed(c, a.client.Despawn(c.Request.Context(), t)) {
		c.Status(http.StatusNoContent)
	}
}

func (a api) respawn(c *gin.Context) {
	if t := a.target(c); t != nil && !failed(c, a.client.Respawn(c.Request.Context(), t)) {
		c.JSON(http.StatusAccepted, gin.H{"status": "requested"})
	}
}

func position(p *pb.Point) gin.H { return gin.H{"x": p.GetX(), "y": p.GetY(), "z": p.GetZ()} }

func (a api) observation(c *gin.Context) {
	id, ok := botID(c)
	if !ok {
		return
	}
	o, err := a.client.Observation(c.Request.Context(), id)
	if failed(c, err) {
		return
	}
	visible := make([]gin.H, 0, len(o.VisibleEntities))
	for _, e := range o.VisibleEntities {
		visible = append(visible, gin.H{
			"id": e.Id, "entity_type": e.EntityType, "position": position(e.Position),
			"source_tick": e.SourceTick, "observed_tick": e.ObservedTick,
		})
	}
	c.JSON(200, gin.H{
		"bot_id": id, "server_tick": o.ServerTick, "dimension": o.Dimension,
		"position": position(o.Position), "rotation": gin.H{"yaw": o.Yaw, "pitch": o.Pitch},
		"health": o.Health, "air": o.Air, "food": o.Food, "alive": o.Alive,
		"in_water": o.InWater, "in_lava": o.InLava, "active_reflex": o.ActiveReflex,
		"navigation_blocked": o.NavigationBlocked, "visible_entities": visible,
	})
}
