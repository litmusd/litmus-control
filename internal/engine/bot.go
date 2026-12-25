package engine

import (
	"context"
	"errors"

	"git.tryst.online/potato/litmus-controller/internal/engine/pb"
)

var errReply = errors.New("unexpected engine response")

func (c *Client) Info(ctx context.Context) (*pb.EngineInfo, error) {
	r, err := c.call(ctx, &pb.Request{Call: &pb.Request_GetEngineInfo{GetEngineInfo: &pb.Empty{}}})
	if err == nil && r.GetInfo() == nil {
		err = errReply
	}
	return r.GetInfo(), err
}
func (c *Client) Bots(ctx context.Context) ([]*pb.Bot, error) {
	r, err := c.call(ctx, &pb.Request{Call: &pb.Request_ListBots{ListBots: &pb.Empty{}}})
	if err == nil && r.GetList() == nil {
		err = errReply
	}
	return r.GetList().GetBots(), err
}
func (c *Client) Bot(ctx context.Context, id uint32) (*pb.Bot, error) {
	r, err := c.call(ctx, &pb.Request{Call: &pb.Request_GetBot{GetBot: id}})
	if err == nil && (r.GetBot().GetTarget() == nil || r.GetBot().Target.BotId != id) {
		err = errReply
	}
	return r.GetBot(), err
}
func (c *Client) Observation(ctx context.Context, id uint32) (*pb.Observation, error) {
	r, err := c.call(ctx, &pb.Request{Call: &pb.Request_GetObservation{GetObservation: id}})
	if err == nil && (r.GetObservation().GetTarget() == nil || r.GetObservation().Target.BotId != id) {
		err = errReply
	}
	return r.GetObservation(), err
}
func (c *Client) Spawn(ctx context.Context, spawn *pb.Spawn) (*pb.Bot, error) {
	r, err := c.call(ctx, &pb.Request{Call: &pb.Request_SpawnBot{SpawnBot: spawn}})
	if err == nil && r.GetBot().GetTarget() == nil {
		err = errReply
	}
	return r.GetBot(), err
}
func (c *Client) ack(ctx context.Context, req *pb.Request) error {
	r, err := c.call(ctx, req)
	if err == nil && r.GetOk() == nil {
		return errReply
	}
	return err
}
func (c *Client) Despawn(ctx context.Context, t *pb.Target) error {
	return c.ack(ctx, &pb.Request{Call: &pb.Request_DespawnBot{DespawnBot: t}})
}
func (c *Client) Respawn(ctx context.Context, t *pb.Target) error {
	return c.ack(ctx, &pb.Request{Call: &pb.Request_RespawnBot{RespawnBot: t}})
}

// Start and Cancel use the Target of the bot observation that motivated the decision.
func (c *Client) Start(ctx context.Context, start *pb.Start) (uint64, error) {
	r, err := c.call(ctx, &pb.Request{Call: &pb.Request_StartOperation{StartOperation: start}})
	if err == nil && r.GetStarted() == 0 {
		err = errReply
	}
	return r.GetStarted(), err
}
func (c *Client) Cancel(ctx context.Context, t *pb.Target, exec uint64) error {
	return c.ack(ctx, &pb.Request{Call: &pb.Request_CancelOperation{CancelOperation: &pb.Cancel{Target: t, ExecutionId: exec}}})
}
