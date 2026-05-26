package main

import (
	"log"
	"os"

	"github.com/awfufu/nyasync/internal/server"
)

func main() {
	logger := log.New(os.Stdout, "", 0)
	if err := server.Run(logger, server.LoadConfigFromEnv()); err != nil {
		logger.Fatalf("[ERROR] %v", err)
	}
}
