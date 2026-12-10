package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ctrl-md/vital-signs-monitor/backend/internal/alerts"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/auth"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/config"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/db"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/devices"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/events"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/httpapi"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/patients"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/pipeline"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/readings"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/scores"
	"github.com/ctrl-md/vital-signs-monitor/backend/internal/ward"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTTTL)
	authHandler, err := auth.NewHandler(auth.NewPGStore(pool), auth.BcryptHasher{}, tokens)
	if err != nil {
		log.Fatalf("auth: %v", err)
	}
	authHandler.WithRegistration(cfg.AllowRegistration)
	if !cfg.AllowRegistration {
		log.Println("sign-up is closed (ALLOW_REGISTRATION=false)")
	}

	hub := events.NewHub()

	deviceStore := devices.NewPGStore(pool)
	patientStore := patients.NewPGStore(pool)
	readingStore := readings.NewPGStore(pool)
	scoreStore := scores.NewPGStore(pool)
	alertStore := alerts.NewPGStore(pool)

	// After a reading is saved: score it, check for an alert, tell the browsers.
	pipe := &pipeline.Pipeline{History: readingStore, Scores: scoreStore, Alerts: alerts.NewEngine(alertStore), Events: hub}
	readingHandler := readings.NewHandler(readingStore)
	readingHandler.OnNew = func(ctx context.Context, rd readings.Reading) {
		if err := pipe.Process(ctx, rd); err != nil {
			log.Printf("pipeline: reading %s: %v", rd.ID, err)
		}
	}

	patientHandler := patients.NewHandler(patientStore)
	patientHandler.OnChange = func(id string) { hub.Publish(events.PatientEdit, id, "") }
	patientHandler.OnDischarge = func(ctx context.Context, id string) {
		if err := alertStore.ResolveForPatient(ctx, id); err != nil {
			log.Printf("alerts: resolve for discharged patient %s: %v", id, err)
		}
	}

	alertHandler := alerts.NewHandler(alertStore)
	alertHandler.OnChange = hub.Publish

	wardService := &ward.Service{Patients: patientStore, Vitals: readingStore, Alerts: alertStore, Devices: deviceStore}

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: httpapi.NewRouter(httpapi.Deps{
			DB:          pool,
			Auth:        authHandler,
			Tokens:      tokens,
			Patients:    patientHandler,
			Devices:     devices.NewHandler(deviceStore),
			DeviceStore: deviceStore,
			Readings:    readingHandler,
			Scores:      scores.NewHandler(scoreStore),
			Alerts:      alertHandler,
			Ward:        ward.NewHandler(wardService),
			Events:      hub,
			CORSOrigins: cfg.CORSOrigins,
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("vitalwatch api listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
