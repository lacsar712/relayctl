package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/lacsar712/relayctl/internal/api"
	"github.com/lacsar712/relayctl/internal/app"
	"github.com/lacsar712/relayctl/internal/config"
)

func main() {
	cfgPath := flag.String("config", "", "optional JSON config path")
	addr := flag.String("addr", "", "listen address override")
	flag.Parse()

	cfg, err := config.LoadJSON(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if *addr != "" {
		cfg.ListenAddr = *addr
	}

	application, err := app.New(cfg)
	if err != nil {
		log.Fatalf("app: %v", err)
	}
	defer func() { _ = application.Close() }()

	if err := application.SeedSensors(time.Now().UTC()); err != nil {
		log.Fatalf("seed: %v", err)
	}

	server := api.NewServer(application, http.NotFoundHandler())
	fmt.Printf("relayctl listening on %s substation=%s\n", cfg.ListenAddr, cfg.SubstationID)
	if err := http.ListenAndServe(cfg.ListenAddr, server.Handler()); err != nil {
		log.Fatal(err)
	}
}
