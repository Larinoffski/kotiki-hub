package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	token := os.Getenv("HUB_PUBLISH_TOKEN")
	if len(token) < 32 || strings.IndexFunc(token, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return fmt.Errorf("HUB_PUBLISH_TOKEN must contain at least 32 printable ASCII characters without spaces")
	}

	hub := newHub(128, 16, 256)
	server := &http.Server{
		Addr:              ":8080",
		Handler:           newHandler(hub, token),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    16 * 1024,
	}
	signalContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if brokers := os.Getenv("KAFKA_BOOTSTRAP_SERVERS"); brokers != "" {
		hub.waitingForKafka.Store(true)
		consumerDone := make(chan struct{})
		go func() {
			defer close(consumerDone)
			hub.runKafkaConsumer(signalContext, brokers)
		}()
		defer func() {
			stop()
			<-consumerDone
		}()
	}

	stopped := make(chan error, 1)
	go func() {
		stopped <- server.ListenAndServe()
	}()

	select {
	case err := <-stopped:
		return err
	case <-signalContext.Done():
		stop()
		hub.close()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		return err
	}
	if err := <-stopped; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
