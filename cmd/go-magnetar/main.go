package main

import (
	"fmt"
	"os"
	"os/user"

	_ "github.com/joho/godotenv/autoload"

	"github.com/wmentor/go-magnetar/internal/cmd"
	_ "github.com/wmentor/go-magnetar/internal/plugins/agent"
	_ "github.com/wmentor/go-magnetar/internal/plugins/archive"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/agent"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/clear"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/compact"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/copy"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/edit"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/exec"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/exit"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/fetch"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/flow"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/flowrestore"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/help"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/hotkeys"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/init"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/new"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/profile"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/prompt"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/read"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/readonly"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/revert"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/session"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/skill"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/stat"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/tool"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/tools"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/version"
	_ "github.com/wmentor/go-magnetar/internal/plugins/chatcmd/write"
	_ "github.com/wmentor/go-magnetar/internal/plugins/confluence"
	_ "github.com/wmentor/go-magnetar/internal/plugins/cve"
	_ "github.com/wmentor/go-magnetar/internal/plugins/file"
	_ "github.com/wmentor/go-magnetar/internal/plugins/flow"
	_ "github.com/wmentor/go-magnetar/internal/plugins/generic"
	_ "github.com/wmentor/go-magnetar/internal/plugins/github"
	_ "github.com/wmentor/go-magnetar/internal/plugins/gitlab"
	_ "github.com/wmentor/go-magnetar/internal/plugins/imap"
	_ "github.com/wmentor/go-magnetar/internal/plugins/indexcmd"
	_ "github.com/wmentor/go-magnetar/internal/plugins/jira"
	_ "github.com/wmentor/go-magnetar/internal/plugins/last_response"
	_ "github.com/wmentor/go-magnetar/internal/plugins/mcpclient"
	_ "github.com/wmentor/go-magnetar/internal/plugins/rag"
	_ "github.com/wmentor/go-magnetar/internal/plugins/skill"
	_ "github.com/wmentor/go-magnetar/internal/plugins/slack"
	_ "github.com/wmentor/go-magnetar/internal/plugins/smtp"
	_ "github.com/wmentor/go-magnetar/internal/plugins/system"
	_ "github.com/wmentor/go-magnetar/internal/plugins/telegram"
	_ "github.com/wmentor/go-magnetar/internal/plugins/web"
)

const (
	userRoot   = "root"
	userRootID = "0"
)

func main() {
	usr, err := user.Current()
	if err != nil {
		fmt.Fprintln(os.Stderr, "get current user info failed")
		os.Exit(1)
	}

	if usr.Username == userRoot || usr.Uid == userRootID {
		fmt.Fprintln(os.Stderr, "go-magnetar can't be run as superuser")
		os.Exit(1)
	}

	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
