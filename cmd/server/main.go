package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"google.golang.org/grpc"

	telegramv1 "telegram-service/gen/telegram/v1"
	"telegram-service/internal/connection"
	grpcserver "telegram-service/internal/transport/grpc"
)

// Config описывает конфигурацию gRPC-сервера.
type Config struct {
	AppID    int
	AppHash  string
	GRPCAddr string
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	manager, err := connection.NewManager(connection.ManagerConfig{
		AppID:   cfg.AppID,
		AppHash: cfg.AppHash,
	})
	if err != nil {
		log.Fatalf("create manager: %v", err)
	}
	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()

		if err := manager.Close(shutdownCtx, connection.DeleteOptions{}); err != nil {
			log.Printf("manager close warning: %v", err)
		}
	}()

	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	grpcSrv := grpc.NewServer()
	telegramv1.RegisterTelegramServiceServer(grpcSrv, grpcserver.New(manager))

	go func() {
		<-ctx.Done()
		grpcSrv.GracefulStop()
	}()

	log.Printf("gRPC server listening on %s", cfg.GRPCAddr)
	if err := grpcSrv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}

func loadConfig() (Config, error) {
	appIDStr := os.Getenv("TG_APP_ID")
	appHash := os.Getenv("TG_APP_HASH")

	if appIDStr == "" || appHash == "" {
		return Config{}, fmt.Errorf("set TG_APP_ID and TG_APP_HASH")
	}

	appID, err := strconv.Atoi(appIDStr)
	if err != nil {
		return Config{}, fmt.Errorf("parse TG_APP_ID: %w", err)
	}

	return Config{
		AppID:    appID,
		AppHash:  appHash,
		GRPCAddr: getenv("GRPC_ADDR", ":50051"),
	}, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
