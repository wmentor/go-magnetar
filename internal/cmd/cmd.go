package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/alecthomas/kong"
	"github.com/pkg/errors"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/agent"
	"github.com/wmentor/go-magnetar/internal/agent/chat"
	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/fork"
	"github.com/wmentor/go-magnetar/internal/http/processor"
	"github.com/wmentor/go-magnetar/internal/http/requester"
	"github.com/wmentor/go-magnetar/internal/mask"
	"github.com/wmentor/go-magnetar/internal/plugin"
	skillplugin "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/skill"
	version "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/version"
	"github.com/wmentor/go-magnetar/internal/printer"
	"github.com/wmentor/go-magnetar/internal/response"
	"github.com/wmentor/go-magnetar/internal/skill"
	"github.com/wmentor/go-magnetar/internal/store"
	"github.com/wmentor/go-magnetar/internal/template"
	"github.com/wmentor/go-magnetar/internal/terminal"
	"github.com/wmentor/go-magnetar/internal/tools"
	"github.com/wmentor/go-magnetar/internal/tui"
)

type Globals struct {
	ConfigDir string   `help:"config directory" env:"MAGNETAR_CONFIG_DIR" type:"path" default:"~/.go-magnetar"`
	File      string   `short:"f" type:"path" help:"Input file"`
	Profile   string   `short:"p" help:"Profile name to use"`
	Skill     string   `help:"Skill name to apply at startup"`
	Session   string   `type:"path" help:"Load conversation session from file"`
	ReadOnly  bool     `long:"read-only" help:"Run in read-only mode"`
	Timing    bool     `name:"enable-timing" help:"Show the execution time of every answer"`
	MCP       bool     `help:"launch in MCP server mode"`
	Server    bool     `help:"launch in HTTP server mode"`
	Daemon    bool     `long:"daemon" short:"d" help:"Run as daemon"`
	Prompt    []string `arg:"" optional:"" help:"Prompt to execute directly"`
}

type cli struct {
	Globals
}

func Execute() error {
	root := &cli{}
	kong.Parse(root,
		kong.Name("go-magnetar"),
		kong.Description("RAG indexer and AI chat agent"),
		kong.UsageOnError(),
		kong.Bind(&root.Globals),
	)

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

	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	if root.Daemon {
		if !root.MCP && !root.Server && cfg.String("mcp.mode") != "http" {
			return errors.New("Daemon mode is only available for MCP servers running over HTTP/HTTPS.")
		}
		fork.Fork()
	}

	if root.Profile != "" {
		_ = cfg.SetProfile(root.Profile)
	}

	if root.MCP || root.Server || isPipe || prompt.Len() > 0 {
		printer.SetDefault(printer.New(io.Discard, false))
	} else {
		printer.SetDefault(printer.New(os.Stderr, false))
	}

	if root.File == "" && !root.MCP && !root.Server && prompt.Len() == 0 && !isPipe {
		version.PrintVersion(cfg.ProfileParamString("llm.model"))
		printEnabledModules(printer.GetDefault(), cfg)
	}

	workDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get work dir error: %w", err)
	}

	skillStore := skill.NewStore(
		filepath.Join(root.ConfigDir, "skills"),
		filepath.Join(workDir, ".go-magnetar", "skills"),
	)

	agentStore := agent.NewStore(
		filepath.Join(root.ConfigDir, "agents"),
		filepath.Join(workDir, ".go-magnetar", "agents"),
	)

	responseStore := response.New(plugin.DefaultResponseStoreSize) // circular buffer with capacity DefaultResponseStoreSize

	rootFS, err := os.OpenRoot(workDir)
	if err != nil {
		return fmt.Errorf("open work dir error: %w", err)
	}
	defer rootFS.Close()

	// Provide the agent's working-directory root to plugins that need
	// filesystem access (generic file tools, web preprocessor).
	plugin.SetRoot(rootFS)

	printer.Verbose(cfg.Bool("verbose") && root.File == "" && !root.MCP && prompt.Len() == 0 && !isPipe)

	maskService := mask.NewService(cfg)
	toolStore := tools.NewStore(maskService)

	state := &plugin.State{
		Config:           cfg,
		ReadOnly:         root.ReadOnly,
		ModeServer:       root.MCP || root.Server,
		SkillStore:       skillStore,
		ResponseStore:    responseStore,
		ToolStore:        toolStore,
		RequesterFactory: requester.NewFactory(cfg),
		Printer:          printer.GetDefault(),
		AgentStore:       agentStore,
		MaskService:      maskService,
		Root:             rootFS,
		WebProcStore:     processor.NewStore(),
	}
	state.TimingEnabled.Store(root.Timing)

	if cfg.Bool("rag.enable") && cfg.String("rag.llm.base_url") != "" {
		// Create store instance
		vecStore, err := store.NewStore(cfg)
		if err != nil {
			return err
		}
		state.VectorStore = vecStore
	}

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

	agent, err := chat.New(cfg, rootFS, toolStore, state.MaskService)
	if err != nil {
		return err
	}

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

		answer, err := agent.Ask(state, txt)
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

func readFileInput(filename string, stdin io.Reader) ([]byte, error) {
	if filename == "-" || filename == "" {
		return io.ReadAll(stdin)
	}

	return os.ReadFile(filename)
}

func loadSession(a *chat.ChatAgent, filename string) error {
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

func printEnabledModules(prnt printer.Printer, cfg *config.Config) {
	has := false
	if cfg.String("confluence.base_url") != "" && cfg.Bool("confluence.enable") {
		prnt.Print(printer.IconModule, "confluence plugin is enabled")
		has = true
	}
	if cfg.String("gitlab.base_url") != "" && cfg.Bool("gitlab.enable") {
		prnt.Print(printer.IconModule, "gitlab plugin is enabled")
		has = true
	}
	if cfg.String("github.base_url") != "" && cfg.Bool("github.enable") {
		prnt.Print(printer.IconModule, "github plugin is enabled")
		has = true
	}
	if cfg.Bool("guard.enable") {
		prnt.Print(printer.IconModule, "guard plugin is enabled")
		has = true
	}
	if cfg.String("jira.base_url") != "" && cfg.Bool("jira.enable") {
		prnt.Print(printer.IconModule, "jira plugin is enabled")
		has = true
	}
	if cfg.String("rag.llm.base_url") != "" && cfg.Bool("rag.enable") {
		prnt.Print(printer.IconModule, "rag plugin is enabled")
		has = true
	}
	if cfg.String("smtp.host") != "" && cfg.Bool("smtp.enable") {
		prnt.Print(printer.IconModule, "smtp plugin is enabled")
		has = true
	}
	if cfg.Bool("ssh.enable") {
		prnt.Print(printer.IconModule, "ssh plugin is enabled")
		has = true
	}
	if cfg.String("telegram.bot_token") != "" && cfg.Bool("telegram.enable") {
		prnt.Print(printer.IconModule, "telegram plugin is enabled")
		has = true
	}
	if has {
		prnt.EmptyLine()
	}
}
