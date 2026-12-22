package server

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"
)

// Subscribe before flushing headers so the first event cannot race registration.
func (a api) events(c *gin.Context) {
	var id uint64
	raw, filter := c.GetQuery("bot_id")
	if filter {
		var err error
		id, err = strconv.ParseUint(raw, 10, 32)
		if err != nil {
			invalid(c, "invalid bot_id")
			return
		}
	}
	events, stop := a.client.Subscribe()
	defer stop()
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Writer.Flush()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case e, ok := <-events:
			if !ok {
				return
			}
			if filter && e.BotId != uint32(id) {
				continue
			}
			data, err := json.Marshal(e)
			if err != nil {
				return
			}
			if _, err = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", e.Type, data); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}
