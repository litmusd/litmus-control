// Read engine capabilities directly, without running the HTTP gateway.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"git.tryst.online/potato/litmus-controller/client"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := client.Dial(ctx, os.Getenv("LITMUS_ENGINE_SOCKET"), os.Getenv("LITMUS_CONTROLLER_TOKEN"))
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()
	info, err := c.Info(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(info.Version, info.Capabilities)
}
