# Request Cancellation

## Overview

go-magnetar supports cancelling long-running operations (Ask and HandleCommand) by pressing the `Esc` key. This allows users to interrupt operations that are taking too long or are no longer needed.

## How It Works

### User Interface

When an operation is in progress (Ask, HandleCommand, or ShellCommand), the status line shows:

```
⠋ Processing request · 5s   esc interrupt
```

Pressing `Esc` during this time will:
1. Cancel the current operation
2. Display a warning message: `⚠ Request cancelled`
3. Return the interface to the ready state

### Implementation

The cancellation mechanism uses Go's `context.Context` for cooperative cancellation:

1. **Context Creation**: When `startSend`, `handleCommand`, or `handleShellCommand` is called, a cancellable context is created:
   ```go
   ctx, cancel := context.WithCancel(context.Background())
   m.cancelMu.Lock()
   m.cancelFunc = cancel
   m.cancelMu.Unlock()
   ```

2. **Esc Handling**: When `Esc` is pressed during a busy state, the cancel function is called:
   ```go
   case "esc":
       if m.busy {
           m.cancelMu.Lock()
           if m.cancelFunc != nil {
               m.cancelFunc()
               m.cancelFunc = nil
           }
           m.cancelMu.Unlock()
           m.busy = false
           m.appendBlock(noticeBlock{text: styWarn.Render("⚠ Request cancelled")})
           m.layout()
       }
   ```

3. **Cleanup**: After the operation completes (either normally or via cancellation), the cancel function is cleared:
   ```go
   m.cancelMu.Lock()
   m.cancelFunc = nil
   m.cancelMu.Unlock()
   cancel()
   ```

4. **Shell Command Cancellation**: For shell commands (both direct execution and `/exec`), the context is passed to `exec.CommandContext`. We use process groups to ensure the entire process tree is killed:
   ```go
   cmd := exec.CommandContext(ctx, "/bin/sh", "-c", line)
   // Set process group ID so we can kill the entire process tree
   cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
   // Set cancel function to kill the entire process group when context is cancelled
   cmd.Cancel = func() error {
       // Kill the entire process group by sending signal to negative PID
       // Use the process PID as PGID since we set Setpgid: true
       if cmd.Process != nil {
           // Kill the entire process group using negative PID
           return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
       }
       return nil
   }
   ```
   
   This ensures that when a command like `sh -c 'sleep 10 & sleep 10 & wait'` is cancelled, all child processes are also terminated, preventing orphan processes.

### Agent Interface

The `Agent` interface methods accept a `context.Context` parameter:

```go
type Agent interface {
    Ask(ctx context.Context, state *plugin.State, input string) (string, error)
    HandleCommand(ctx context.Context, line string, commands []plugin.ChatCommand, state *plugin.State) (*plugin.ChatCommandResponse, error)
}
```

### Current Limitations

As of this implementation, the context is passed to the agent methods but is not yet propagated to:
- HTTP requests to LLM providers
- Tool executions
- Internal operations within the agent

This means that pressing `Esc` will cancel the operation at the TUI level, but the underlying operations may continue until they complete or timeout on their own.

**Note**: Shell commands (both direct execution and via `/exec`) are fully cancellable. The context is passed to `exec.CommandContext`, and we use process groups (`Setpgid: true`) to ensure the entire process tree is killed when cancelled, preventing orphan processes.

### Future Enhancements

To fully support cancellation, the following changes are needed:

1. **HTTP Client Context**: Pass the context to HTTP clients used for LLM API calls
2. **Tool Context**: Pass the context to tool execution functions
3. **Agent Internal Operations**: Check `ctx.Done()` at key points in the agent's processing loop

Example of what needs to be added in `ChatAgent.Ask`:

```go
func (a *ChatAgent) Ask(ctx context.Context, state *plugin.State, input string) (string, error) {
    // Check for cancellation before each major operation
    select {
    case <-ctx.Done():
        return "", ctx.Err()
    default:
    }
    
    // Pass context to HTTP client
    req, err := http.NewRequestWithContext(ctx, "POST", url, body)
    // ...
}
```

## Testing

Tests verify that:
- `cancelFunc` is properly set when operations start
- Calling `cancelFunc` cancels the operation
- `cancelFunc` is cleared after operations complete
- The agent detects cancellation via `ctx.Done()`
- No race conditions occur when accessing `cancelFunc` from multiple goroutines
- Shell commands can be cancelled via Esc (tested with `sleep 10` command)
- Shell commands with child processes are properly cancelled (entire process group is killed)
- `/exec` command properly kills the entire process tree when cancelled

The tests use a mutex (`cancelMu`) to protect concurrent access to `cancelFunc`, ensuring thread safety.

Test performance has been optimized:
- Block limit tests use direct array initialization instead of calling `appendBlock` for each block
- Cancellation tests use shorter timeouts and proper synchronization
- All tests in `internal/tui` complete in ~1.5 seconds (down from ~77 seconds)

See `internal/tui/cancellation_test.go`, `internal/tui/blocks_limit_test.go`, and `internal/plugins/chatcmd/exec/cancellation_test.go` for examples.

## Usage Example

```
> What is the meaning of life?
⠋ Processing request · 2s   esc interrupt
[Press Esc]
⚠ Request cancelled
> 
```

## Notes

- Cancellation only works when an operation is in progress (status shows "Processing request")
- The `Esc` key has different behavior when not busy:
  - Hides the command picker if visible
  - Hides the completion picker if visible
- Cancellation is cooperative - the operation must check `ctx.Done()` to respond to cancellation
- Currently, cancellation stops the TUI from waiting for the result, but background operations may continue
