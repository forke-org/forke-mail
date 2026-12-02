// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package main

import (
	"context"
	"errors"
	"fmt"
	"forkemail/internal/alerts"
	"forkemail/internal/auth"
	"forkemail/internal/billing"
	"forkemail/internal/guard"
	"forkemail/internal/oauth"
	"forkemail/internal/plans"
	"forkemail/internal/smtpserver"
	"forkemail/internal/statusmail"
	"forkemail/internal/workflows"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"forkemail/internal/config"
	"forkemail/internal/db"
	"forkemail/internal/domains"
	"forkemail/internal/feedback"
	"forkemail/internal/forke"
	"forkemail/internal/lifecycle"
	"forkemail/internal/ratelimit"
	"forkemail/internal/relay"
	"forkemail/internal/sender"
	"forkemail/internal/ses"
	"forkemail/internal/sns"
	"forkemail/internal/tracking"
	"forkemail/internal/transactional"
	"forkemail/internal/unsub"
	"forkemail/internal/workspaces"

	"github.com/aws/aws-sdk-go-v2/service/sesv2"
)

const limiterIdleTimeout = 10 * time.Minute

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}

	var admins *forke.Directory
	if cfg.ForkeDatabaseURL != "" {
		forkePool, err := db.Connect(ctx, cfg.ForkeDatabaseURL)
		if err != nil {
			return fmt.Errorf("forke database: %w", err)
		}
		defer forkePool.Close()
		admins = &forke.Directory{Pool: forkePool}
		visible, err := admins.VisibleAdmins(ctx)
		if err != nil {
			return fmt.Errorf("forke admins table: %w", err)
		}
		if visible == 0 {
			slog.Warn("forke admins table returns no rows for this database user; check row-level security policies, every login will fail")
		}
		slog.Info("forke admins", "visible", visible)
	}

	workspaces.SetMonthlyLimit(cfg.SendMonthlyLimit)
	lim := limiters{public: ratelimit.NewStore(), keys: ratelimit.NewStore(), failures: ratelimit.NewStore()}
	processor := &feedback.Processor{Pool: pool, Reputation: feedback.Thresholds{
		MaxBounceRate: cfg.MaxBounceRate, MaxComplaintRate: cfg.MaxComplaintRate, MinSample: cfg.ReputationMinSample,
		WarnBounceRate: cfg.WarnBounceRate, WarnComplaintRate: cfg.WarnComplaintRate,
	}}
	svc := services{identities: domains.Local{}, feedback: processor, sendingMode: func() string { return "log" }, admins: admins}
	if cfg.Razorpay.Enabled() {
		svc.billingClient = billing.NewRazorpayClient(cfg.Razorpay.KeyID, cfg.Razorpay.KeySecret)
	}
	var tasks []func(context.Context)
	tasks = append(tasks, billing.Runner{Pool: pool, Client: svc.billingClient}.Run)
	developer, err := newDeveloperServices(pool)
	if err != nil {
		return err
	}
	svc.developer = developer
	tasks = append(tasks, developer.Run)
	var mailer sender.Sender = sender.LogSender{Pool: pool, Feedback: processor}
	var account *ses.Account
	if cfg.SMTP() {
		mailer = relay.Sender{Config: cfg.Relay}
		svc.identities = relay.Identities{Allowed: cfg.Relay.AllowedSenders}
		svc.sendingMode = func() string { return "smtp" }
	}
	if cfg.SES() {
		awsCfg, err := ses.LoadConfig(ctx, cfg.AWS.Region)
		if err != nil {
			return err
		}
		client := sesv2.NewFromConfig(awsCfg)
		mailer = ses.Sender{Client: client, ConfigurationSet: cfg.AWS.ConfigurationSet}
		account = &ses.Account{Client: client, Pool: pool}
		identities := ses.Identities{Client: client}
		svc.identities = identities
		svc.verifier = sns.NewVerifier(cfg.AWS.Region, cfg.AWS.TopicARN)
		svc.sendingMode = account.Mode
		tasks = append(tasks, account.Run, func(ctx context.Context) { domains.RunPoller(ctx, pool, identities) })
	}
	worker := sender.NewWorker(pool, mailer, unsub.Signer{Secret: []byte(cfg.UnsubscribeSecret)},
		cfg.PublicBaseURL, cfg.SendRatePerSec, cfg.TrialSendRatePerSec)
	svc.sendRate = worker.GlobalRate
	tracker := tracking.NewTracker([]byte(cfg.UnsubscribeSecret), cfg.PublicBaseURL)
	worker.Tracker = &tracker
	svc.dispatcher = transactional.NewDispatcher(pool, mailer, worker, tracker)
	notifier := &alerts.Notifier{Pool: pool, Mail: transactional.Service{Pool: pool, Dispatcher: svc.dispatcher},
		WorkspaceID: cfg.AlertWorkspaceID, From: cfg.AlertFrom, AppURL: cfg.PublicBaseURL}
	if cfg.SMTPServer.Enabled() {
		backend := &smtpserver.Backend{Keys: &auth.Authenticator{Pool: pool}, Mail: transactional.Service{Pool: pool, Dispatcher: svc.dispatcher}}
		tasks = append(tasks, func(ctx context.Context) { smtpserver.Run(ctx, cfg.SMTPServer, backend) })
	}
	if cfg.StatusSourceURL != "" {
		tasks = append(tasks, (&statusmail.Notifier{Handler: statusMail(cfg, pool, svc.dispatcher), Source: cfg.StatusSourceURL}).Run)
	}
	tasks = append(tasks, (&oauth.Server{Pool: pool}).Run)
	tasks = append(tasks, guard.Guard{Pool: pool, MaxBounceRate: cfg.GuardBounceRate, MaxComplaintRate: cfg.GuardComplaintRate, MinSample: 200}.Run)
	plans.ChargeIndiaGST = cfg.Razorpay.Seller.GSTRegistered
	billingNotices := &billing.Notifier{Pool: pool, Mail: transactional.Service{Pool: pool, Dispatcher: svc.dispatcher},
		WorkspaceID: cfg.AlertWorkspaceID, From: cfg.AlertFrom, AppURL: cfg.PublicBaseURL}
	tasks = append(tasks, billingNotices.Run)
	tasks = append(tasks, notifier.Run, workflows.Runner{Pool: pool, Mail: transactional.Service{Pool: pool, Dispatcher: svc.dispatcher}}.Run)
	if cfg.SMTP() {
		quota := relay.Quota{Pool: pool, SendRate: cfg.SendRatePerSec, DailyLimit: cfg.Relay.DailyLimit, MonthlyLimit: cfg.Relay.MonthlyLimit, Apply: worker.SetLimits}
		usage, err := quota.Refresh(ctx)
		if err != nil {
			return fmt.Errorf("smtp quota: %w", err)
		}
		slog.Info("smtp relay", "addr", cfg.Relay.Addr(), "tls", cfg.Relay.TLS, "daily_limit", cfg.Relay.DailyLimit,
			"monthly_limit", cfg.Relay.MonthlyLimit, "sent_24h", usage.Last24Hours, "sent_month", usage.ThisMonth)
		tasks = append(tasks, quota.Run, func(ctx context.Context) { domains.RunPoller(ctx, pool, svc.identities) })
	} else if account == nil {
		if err := worker.SetLimits(sender.Limits{MaxSendRate: cfg.SendRatePerSec}); err != nil {
			return err
		}
	}
	if account != nil {
		account.Apply = worker.SetLimits
		snap, err := account.Refresh(ctx)
		if err != nil {
			return fmt.Errorf("ses get account: %w", err)
		}
		slog.Info("ses account", "region", cfg.AWS.Region, "production", snap.ProductionAccess, "sending_enabled", snap.SendingEnabled,
			"max_send_rate", snap.Limits.MaxSendRate, "max_24h", snap.Limits.Max24HourSend, "sent_24h", snap.Limits.SentLast24Hours)
	}

	var background sync.WaitGroup
	for _, task := range append(tasks,
		worker.Run,
		svc.dispatcher.Run,
		lifecycle.Runner{Pool: pool}.Run,
		func(ctx context.Context) { sender.RunSweeper(ctx, pool) },
		func(ctx context.Context) { lim.public.Janitor(ctx, limiterIdleTimeout) },
		func(ctx context.Context) { lim.keys.Janitor(ctx, limiterIdleTimeout) },
		func(ctx context.Context) { lim.failures.Janitor(ctx, limiterIdleTimeout) },
	) {
		background.Add(1)
		go func() {
			defer background.Done()
			task(ctx)
		}()
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           newRouter(cfg, pool, lim, svc),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	serveErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.Addr, "env", cfg.Env, "sender", cfg.SenderDriver)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		stop()
		background.Wait()
		return err
	case <-ctx.Done():
	}
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err = srv.Shutdown(shutdownCtx)
	background.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
