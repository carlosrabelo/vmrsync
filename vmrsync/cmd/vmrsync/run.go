package main

import (
	"fmt"
	"log"
	"os"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/check"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/cli"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/completion"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/config"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/prepare"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/roots"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/rsyncrun"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/status"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/syncrun"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/usage"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/version"
)

func isHelpArg(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "help"
}

func commandArgs(flags, rest []string) []string {
	args := make([]string, 0, len(flags)+len(rest))
	args = append(args, flags...)
	args = append(args, rest...)
	return args
}

func prepareRemoteRoot(sel *roots.Selection) string {
	if sel != nil {
		if sel.Remote != "" {
			return sel.Remote
		}
		return config.StagingRoot(sel.Local)
	}
	cfg := &config.AppConfig{}
	rsyncrun.SetupEnvironment(cfg)
	return config.StagingRoot(cfg.LocalRoot)
}

func run(osArgs []string) {
	if len(osArgs) < 2 {
		usage.Print()
		os.Exit(0)
	}

	if isHelpArg(osArgs[1]) {
		usage.Print()
		os.Exit(0)
	}

	command, rest, flags, err := cli.FindCommand(osArgs[1:])
	if err != nil {
		log.Fatal(err)
	}
	selection, remainingFlags, err := cli.SplitRootOptions(flags)
	if err != nil {
		log.Fatal(err)
	}

	if command == "" {
		if len(remainingFlags) > 0 || selection != nil {
			log.Fatalf("command not specified; options must precede the command")
		}
		usage.Print()
		os.Exit(0)
	}

	noOptions := func() {
		if len(remainingFlags) > 0 || selection != nil {
			log.Fatalf("%s takes no options", command)
		}
	}
	args := commandArgs(remainingFlags, rest)

	switch command {
	case "version":
		noOptions()
		fmt.Printf("VM RSync v%s\n", version.Version)
		os.Exit(0)
	case "help":
		noOptions()
		usage.Print()
		os.Exit(0)
	case "prepare":
		prepare.RunForRoot(args, prepareRemoteRoot(selection))
		os.Exit(0)
	case "completion":
		noOptions()
		if len(rest) > 0 && isHelpArg(rest[0]) {
			usage.Print()
			os.Exit(0)
		}
		if len(rest) != 1 {
			log.Fatalf("usage: vmrsync completion bash|zsh|fish")
		}
		if err := completion.Install(rest[0]); err != nil {
			log.Fatalf("[ERROR] failed to install completion: %v", err)
		}
		os.Exit(0)
	case "check":
		check.Run(args, selection)
		os.Exit(0)
	case "restore", "backup":
		cfg := cli.ParseSyncArgs(command, args)
		rsyncrun.SetupEnvironment(cfg)
		cli.ApplyRootSelection(cfg, selection)
		rsyncrun.RunSync(cfg)
	case "sync":
		cfg := cli.ParseSyncArgs(command, args)
		rsyncrun.SetupEnvironment(cfg)
		cli.ApplyRootSelection(cfg, selection)
		if err := syncrun.Run(cfg, os.Stdout); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	case "status":
		cfg := cli.ParseStatusArgs(args)
		rsyncrun.SetupEnvironment(cfg)
		cli.ApplyRootSelection(cfg, selection)
		if err := status.Run(cfg, os.Stdout); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	default:
		log.Fatalf("Invalid command '%s'. Must be 'restore', 'backup', 'sync', 'status', 'prepare', 'check', 'completion', 'version', or 'help'.", command)
	}
}
