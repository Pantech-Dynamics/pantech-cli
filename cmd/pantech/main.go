// Command pantech manages Pantech Dynamics cloud from the terminal.
package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/cli"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

// Exit codes, for scripts:
//
//	1  anything else
//	2  bad usage (cobra's own errors)
//	3  not signed in, or the key was refused (401) or lacks the scope (403)
//	4  not found (404)
//	5  an operation, order (domain orders too), connection check, scan,
//	   migration proposal, DNS record change, certificate request or dynamic IP
//	   setup finished, but failed
//	130 interrupted
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	root, notice := cli.NewRoot()
	err := root.ExecuteContext(ctx)
	if err == nil {
		notice()
		return
	}
	if errors.Is(err, context.Canceled) {
		os.Exit(130)
	}
	// A command that ran another program (ssh) exits with its code, having
	// nothing of its own to say.
	if code, ok := cli.ExitStatus(err); ok {
		os.Exit(code)
	}
	output.New(false, false).Error(err)
	notice()
	os.Exit(exitCode(err))
}

func exitCode(err error) int {
	var problem *api.Problem
	var failed *api.OperationFailed
	var orderFailed *api.OrderFailed
	var migrateFailed *api.MigrateFailed
	var domainOrderFailed *api.DomainOrderFailed
	var recordFailed *api.DNSRecordFailed
	var certFailed *api.CertificateFailed
	var dynamicIPFailed *api.DynamicIPFailed
	switch {
	case cli.IsNotSignedIn(err):
		return 3
	case errors.As(err, &problem) && (problem.Status == 401 || problem.Status == 403):
		return 3
	case errors.As(err, &problem) && problem.Status == 404:
		return 4
	case errors.As(err, &failed), errors.As(err, &orderFailed), errors.As(err, &migrateFailed),
		errors.As(err, &domainOrderFailed), errors.As(err, &recordFailed), errors.As(err, &certFailed),
		errors.As(err, &dynamicIPFailed):
		return 5
	case cli.IsUsage(err):
		return 2
	}
	return 1
}
