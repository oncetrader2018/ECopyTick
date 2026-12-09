package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ecopytick/internal/auth"
	"ecopytick/internal/config"
	"ecopytick/internal/handler"
	"ecopytick/internal/model"
	"ecopytick/internal/router"
	"ecopytick/internal/service"
	"ecopytick/internal/store"
	"ecopytick/internal/ui"
)

func main() {
	configPath := flag.String("config", "", "path to YAML config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx := context.Background()
	st, err := store.New(ctx, cfg.Store)
	if err != nil {
		log.Fatalf("init store (%s): %v", cfg.Store.Backend, err)
	}
	defer st.Close()

	// 种子账号
	seedAccounts(ctx, st, cfg)

	a := auth.New(cfg.Auth.JWTSecret, cfg.Auth.TokenTTLMinutes)
	svc := service.New(st, a, cfg)
	h := handler.New(svc, a, cfg)

	var uiHandler http.Handler
	if cfg.UI.Enabled {
		uiHandler = ui.Handler()
	}

	engine := router.New(svc, h, cfg, uiHandler)

	srv := &http.Server{
		Addr:    cfg.Server.HTTPAddr,
		Handler: engine,
	}

	go func() {
		log.Printf("ECopyAPI listening on %s (store=%s)", cfg.Server.HTTPAddr, st.Name())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	// 优雅关闭
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}

func seedAccounts(ctx context.Context, st store.Store, cfg *config.Config) {
	for _, m := range cfg.Seed.Masters {
		if err := st.SaveMaster(ctx, &model.Master{
			ID:        m.ID,
			Name:      m.Name,
			APIKey:    m.APIKey,
			APISecret: m.APISecret,
			CreatedAt: time.Now(),
		}); err != nil {
			log.Printf("seed master %s: %v", m.ID, err)
		}
	}
	for _, s := range cfg.Seed.Slaves {
		if err := st.SaveSlave(ctx, &model.Slave{
			ID:        s.ID,
			Name:      s.Name,
			APIKey:    s.APIKey,
			APISecret: s.APISecret,
			CreatedAt: time.Now(),
		}); err != nil {
			log.Printf("seed slave %s: %v", s.ID, err)
		}
	}
}
