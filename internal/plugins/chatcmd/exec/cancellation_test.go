package execplugin

import (
	"context"
	"testing"
	"time"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

func TestExecCommandCancellation(t *testing.T) {
	t.Parallel()

	p := &Plugin{}
	if err := p.Init(&plugin.State{Config: &nopConfig{}}, &registrationHub{}); err != nil {
		t.Fatal(err)
	}

	// Create a context that we can cancel
	ctx, cancel := context.WithCancel(context.Background())

	// Start the command in a goroutine
	done := make(chan bool)
	go func() {
		params := &plugin.ChatCommandInput{
			Args: "sleep 10",
		}
		_, _ = p.execute(ctx, params)
		done <- true
	}()

	// Wait a bit for the command to start
	time.Sleep(100 * time.Millisecond)

	// Cancel the context
	cancel()

	// Wait for the command to complete
	select {
	case <-done:
		// Good, command completed
	case <-time.After(2 * time.Second):
		t.Error("Command should have been cancelled within 2 seconds")
	}
}

func TestExecCommandCancellationWithChildProcesses(t *testing.T) {
	t.Parallel()

	p := &Plugin{}
	if err := p.Init(&plugin.State{Config: &nopConfig{}}, &registrationHub{}); err != nil {
		t.Fatal(err)
	}

	// Create a context that we can cancel
	ctx, cancel := context.WithCancel(context.Background())

	// Start a command that spawns child processes
	done := make(chan bool)
	go func() {
		params := &plugin.ChatCommandInput{
			// This creates a shell that spawns sleep processes
			Args: "sh -c 'sleep 10 & sleep 10 & wait'",
		}
		_, _ = p.execute(ctx, params)
		done <- true
	}()

	// Wait a bit for the command to start
	time.Sleep(200 * time.Millisecond)

	// Cancel the context
	cancel()

	// Wait for the command to complete
	select {
	case <-done:
		// Good, command completed
	case <-time.After(2 * time.Second):
		t.Error("Command with child processes should have been cancelled within 2 seconds")
	}
}
