package main

import (
	"log"
	"os"

	"github.com/awfufu/nyasync/internal/client"
)

func main() {
	logger := log.New(os.Stdout, "", 0)
	config, err := client.ParseArgs(os.Args[1:])
	if err != nil {
		logger.Fatalf("[ERROR] %v", err)
	}
	if err := client.Run(logger, config); err != nil {
		logger.Fatalf("[ERROR] %v", err)
	}
}
