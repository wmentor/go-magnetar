package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alecthomas/kong"
	"github.com/pkg/errors"
	"github.com/sashabaranov/go-openai"

	chat "github.com/wmentor/go-magnetar/internal/agent"
	"github.com/wmentor/go-magnetar/internal/ask"
	"github.com/wmentor/go-magnetar/internal/common"
	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/flow"
	"github.com/wmentor/go-magnetar/internal/fork"
	"github.com/wmentor/go-magnetar/internal/http/processor"
	"github.com/wmentor/go-magnetar/internal/http/requester"
	"github.com/wmentor/go-magnetar/internal/mask"
	mcpstorage "github.com/wmentor/go-magnetar/internal/mcp/storage"
	"github.com/wmentor/go-magnetar/internal/plugin"
	skillplugin "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/skill"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/printer/multi"
	"github.com/wmentor/go-magnetar/internal/response"
	"github.com/wmentor/go-magnetar/internal/security"
	"github.com/wmentor/go-magnetar/internal/skill"
	"github.com/wmentor/go-magnetar/internal/store"
	"github.com/wmentor/go-magnetar/internal/template"
	"github.com/wmentor/go-magnetar/internal/terminal"
	"github.com/wmentor/go-magnetar/internal/tools"
	"github.com/wmentor/go-magnetar/internal/tui"
	"github.com/wmentor/go-magnetar/internal/version"
)

type Globals struct {
	ConfigDir string   `help:"config directory" env:"MAGNETAR_CONFIG_DIR" type:"path" default:"~/.go-magnetar"`
	Backup    fileFlag `placeholder:"[FILE]" xor:"backup" help:"Save the config directory to a ZIP archive and exit"`
	Restore   string   `placeholder:"FILE" type:"path" xor:"backup" help:"Restore the config directory from a ZIP archive and exit"`
	Setup     bool     `help:"Run interactive configuration wizard"`
	File      string   `short:"f" type:"path" help:"Input file"`
	Profile   string   `short:"p" help:"Profile name to use"`
	Agent     string   `long:"agent" short:"a" default:"generic" help:"Agent name"`
	Skill     string   `help:"Skill name to apply at startup"`
	Session   string   `type:"path" help:"Load conversation session from file"`
	ReadOnly  bool     `long:"read-only" help:"Run in read-only mode"`
	MCP       bool     `help:"launch in MCP server mode"`
	ACP       bool     `help:"launch in ACP (Agent Client Protocol) server mode"`
	Server    bool     `help:"launch in HTTP server mode"`
	Daemon    bool     `long:"daemon" short:"d" help:"Run as daemon"`
	NoStream  bool     `long:"no-stream" help:"Disable streaming"`
	AuditLog  bool     `long:"audit-log" help:"Enable audit logging to file"`
	Prompt    []string `arg:"" optional:"" help:"Prompt to execute directly"`
	Version   bool     `short:"v" help:"Show version"`
}

type cli struct {
	Globals
}

func Execute() error {
	root := &cli{}
	kong.Parse(root,
		kong.Name("go-magnetar"),
		kong.Description("Multi-agent TUI: agents, knowledge base, MCP server, codecs and security"),
		kong.UsageOnError(),
		kong.Bind(&root.Globals),
	)

	if root.Version {
		fmt.Println(versionString())
		return nil
	}

	// Must run before the config directory is created or synced with the templates.
	if root.Backup.Given || root.Restore != "" {
		return backupFlow(&root.Globals, os.Stdout, printer.New(os.Stderr, false))
	}

	var prompt strings.Builder

	for _, item := range root.Prompt {
		if v := strings.TrimSpace(item); v != "" {
			if prompt.Len() > 0 {
				prompt.WriteString("\n")
			}
			prompt.WriteString(v)
		}
		if prompt.Len() > 0 {
			prompt.WriteString("\n\n")
		}
	}

	isPipe := terminal.IsStdinPipe()

	configPath := filepath.Join(root.ConfigDir, "config.yml")

	// Ensure config directory and sync templates
	if err := template.EnsureConfigDir(root.ConfigDir, printer.GetDefault()); err != nil {
		return fmt.Errorf("ensure config dir error: %w", err)
	}

	// Run configuration wizard if --setup flag is set
	if root.Setup {
		return configureFlow(&root.Globals)
	}

	// Must run before fork.Fork: a daemon has no terminal to report a wrong --profile to.
	cfg, err := loadConfig(configPath, root.Profile)
	if err != nil {
		return err
	}

	if root.Daemon {
		if !root.MCP && !root.Server && cfg.String("mcp.mode") != "http" {
			return errors.New("Daemon mode is only available for MCP servers running over HTTP/HTTPS.")
		}
		fork.Fork()
	}

	if root.MCP || root.ACP || root.Server || isPipe || prompt.Len() > 0 {
		printer.SetDefault(printer.New(io.Discard, false))
	} else {
		printer.SetDefault(printer.New(os.Stderr, false))
	}

	// Stage 1.5: Audit log setup — open log file if audit-log is enabled.
	// Multi-printer creation is deferred until after we know if we're in interactive mode.
	var auditFile *os.File
	if root.AuditLog {
		logsDir := filepath.Join(root.ConfigDir, "logs")
		if err := os.MkdirAll(logsDir, 0o755); err != nil {
			return fmt.Errorf("audit-log: create logs directory: %w", err)
		}

		logName := fmt.Sprintf("log-%s.log", time.Now().Format("2006-01-02-15-04"))
		logPath := filepath.Join(logsDir, logName)

		var err error
		auditFile, err = os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return fmt.Errorf("audit-log: open log file: %w", err)
		}
		defer auditFile.Close()
	}

	workDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get work dir error: %w", err)
	}

	skillStore := skill.NewStore(skillDirs(root.ConfigDir, workDir)...)

	agentStore := chat.NewStore(
		filepath.Join(root.ConfigDir, "agents"),
		filepath.Join(workDir, ".go-magnetar", "agents"),
	)

	responseStore := response.New(plugin.DefaultResponseStoreSize) // circular buffer with capacity DefaultResponseStoreSize

	rootFS, err := security.NewFileGuard(workDir, cfg)
	if err != nil {
		return fmt.Errorf("create file guard error: %w", err)
	}
	defer rootFS.Close()

	printer.Verbose(cfg.Bool("verbose") && root.File == "" && !root.MCP && !root.ACP && prompt.Len() == 0 && !isPipe)

	maskService := mask.NewService(cfg)
	toolStore := tools.NewStore(maskService)

	// For interactive TUI mode, we'll use a special printer that sends messages to the TUI
	// For non-interactive modes, use the standard printer
	isInteractive := root.File == "" && !isPipe && prompt.Len() == 0 && !root.MCP && !root.ACP && !root.Server

	var currentPrinter printer.Printer
	if isInteractive {
		// Create TUI printer without program yet (will be set later in tui.Run)
		tuiPrinter := tui.NewTUIPrinter(nil, printer.GetDefault(), cfg.Bool("verbose"))
		if root.AuditLog {
			// In interactive mode with audit log, wrap TUI printer and file printer
			filePrinter := printer.New(auditFile, true)
			currentPrinter = multi.New(tuiPrinter, filePrinter)
		} else {
			currentPrinter = tuiPrinter
		}
		printer.SetDefault(currentPrinter)
	} else {
		if root.AuditLog {
			// In non-interactive mode with audit log, wrap default printer and file printer
			filePrinter := printer.New(auditFile, true)
			defaultPrinter := printer.GetDefault()
			multiPrinter := multi.New(defaultPrinter, filePrinter)
			printer.SetDefault(multiPrinter)
			currentPrinter = multiPrinter
		} else {
			currentPrinter = printer.GetDefault()
		}
	}

	state := &plugin.State{
		Config:           cfg,
		ReadOnly:         root.ReadOnly,
		ModeServer:       root.MCP || root.Server,
		Stream:           isInteractive && !root.NoStream, // Enable streaming for interactive TUI mode
		SkillStore:       skillStore,
		ResponseStore:    responseStore,
		ToolStore:        toolStore,
		RequesterFactory: requester.NewFactory(cfg, currentPrinter),
		Printer:          currentPrinter,
		AgentStore:       agentStore,
		MaskService:      maskService,
		Root:             rootFS,
		WebProcStore:     processor.NewStore(),
	}

	// Human approval service for guarded commands and flow human_check
	// transitions: interactive modes ask via the terminal printer; ACP mode
	// installs its own service in acpFlow (the printer must never read stdin
	// in ACP mode — it carries the JSON-RPC protocol stream).
	if !root.ACP {
		state.AskService = ask.NewPrinterService(currentPrinter)
	}

	// Set state in FileGuard for read-only mode enforcement.
	// This must be called after state creation but before plugin initialization,
	// because plugins may perform file operations during Init() that need to respect
	// the ReadOnly flag. The FileGuard.Check() method uses state.ReadOnly to deny
	// write operations when read-only mode is active.
	rootFS.SetState(state)

	if cfg.Bool("rag.enable") && cfg.String("rag.llm.base_url") != "" {
		// Create store instance
		vecStore, err := store.NewStore(cfg)
		if err != nil {
			return err
		}
		state.VectorStore = vecStore
	}

	// Initialize MCP storage
	mcpStore := mcpstorage.New(currentPrinter)
	mcpDir := filepath.Join(root.ConfigDir, "mcp")
	if err := mcpStore.Load(mcpDir); err != nil {
		return fmt.Errorf("mcp: failed to load configs: %w", err)
	}
	state.MCPStorage = mcpStore

	// Initialize flow storage
	flowStore := flow.NewStore(currentPrinter, newAgentStoreAdapter(agentStore, state))
	// NOTE: no AskService is installed into the flow store here. Terminal
	// modes keep the printer-based human_check approval, which accepts
	// free-text adjustment feedback ("yes or specify adjustments"). Only
	// ACP mode installs a (boolean) AskService — see acpFlow.
	if err := flowStore.Load(
		filepath.Join(root.ConfigDir, "flows"),
		filepath.Join(workDir, ".go-magnetar", "flows"),
	); err != nil {
		return fmt.Errorf("flow: failed to load flows: %w", err)
	}
	state.FlowStore = flowStore

	if err := plugin.InitAll(state); err != nil {
		return err
	}

	defer plugin.Stop()

	if root.Server {
		return serverFlow(state)
	}

	if root.MCP {
		mcpFlow(state)
		return nil
	}

	if root.ACP {
		acpFlow(state, root.Agent, root.ConfigDir)
		return nil
	}

	agent, err := chat.New(root.Agent, state, nil)
	if err != nil {
		return err
	}
	agent.SetMainFlag(true)

	if root.Session != "" {
		if err := loadSession(agent, root.Session); err != nil {
			return fmt.Errorf("failed to load session: %w", err)
		}
		printer.ToolCall(printer.IconDone, "session was loaded from "+root.Session)
		printer.EmptyLine()
	}

	var skill *plugin.Skill

	// Validate skill if specified
	if root.Skill != "" {
		skill, err = skillStore.Get(context.Background(), root.Skill)
		if err != nil {
			return fmt.Errorf("failed to load skill '%s': %w", root.Skill, err)
		}
		if !skill.Enable {
			return fmt.Errorf("skill '%s' is not enabled", root.Skill)
		}
	}

	if root.File != "" || isPipe || prompt.Len() > 0 {
		if root.File != "" || isPipe {
			data, err := readFileInput(root.File, os.Stdin)
			if err != nil {
				return errors.Wrapf(err, "read file %s error", root.File)
			}
			prompt.Write(data)
		}

		txt := prompt.String()

		if skill != nil {
			txt = skillplugin.MakeApplySkillMessage(skill, txt)
		}

		for _, preprocessor := range plugin.Preprocessors() {
			if str, err := preprocessor(context.Background(), txt); err == nil {
				txt = str
			} else {
				printer.Error("chat: preprocessor error", "err", err)
			}
		}

		answer, err := agent.Ask(context.Background(), txt)
		if err != nil {
			return errors.Wrap(err, "agent error")
		}

		fmt.Println(answer)

		return nil
	}

	// Run modern TUI
	adapter := tui.NewChatAgentAdapter(agent, state)
	return tui.Run(tui.Options{
		Config:    cfg,
		State:     state,
		Cwd:       workDir,
		Agent:     adapter,
		SkillName: root.Skill,
	})
}

func versionString() string {
	return "go-magnetar " + version.GetVersion()
}

// loadConfig reads the config file and applies the --profile flag. An empty profile
// keeps the one from the config file.
func loadConfig(path, profile string) (*config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return nil, err
	}

	if profile != "" {
		if err := cfg.SetProfile(profile); err != nil {
			return nil, fmt.Errorf("set profile %q: %w", profile, err)
		}
	}

	return cfg, nil
}

// skillDirs returns the directories skills are loaded from, lowest priority first:
// the skill store lets a later directory override the skills of an earlier one.
func skillDirs(configDir, workDir string) []string {
	return []string{
		common.ExpandHome("~/.claude/skills"),
		common.ExpandHome("~/.agents/skills"),
		filepath.Join(configDir, "skills"),
		filepath.Join(workDir, ".claude", "skills"),
		filepath.Join(workDir, ".agents", "skills"),
		filepath.Join(workDir, ".go-magnetar", "skills"),
	}
}

func readFileInput(filename string, stdin io.Reader) ([]byte, error) {
	if filename == "-" || filename == "" {
		return io.ReadAll(stdin)
	}

	return os.ReadFile(filename)
}

func loadSession(a *chat.Agent, filename string) error {
	data, err := os.ReadFile(filename)
	if err != nil {
		return err
	}

	var msgs []openai.ChatCompletionMessage
	if err := json.Unmarshal(data, &msgs); err != nil {
		return err
	}

	a.SetMessages(msgs)
	return nil
}
