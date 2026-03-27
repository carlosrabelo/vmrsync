package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/carlosrabelo/vmrsync/vmrsync/internal/argv"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/cli"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/config"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/prepare"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/rsyncrun"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/sshcli"
	"github.com/carlosrabelo/vmrsync/vmrsync/internal/usage"
)

var binaryPath string

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "vmrsync-test")
	if err != nil {
		panic("failed to create temp dir: " + err.Error())
	}
	defer os.RemoveAll(tmp)

	binaryPath = filepath.Join(tmp, "vmrsync")
	out, err := exec.Command("go", "build", "-o", binaryPath, ".").CombinedOutput()
	if err != nil {
		panic("failed to build binary: " + string(out))
	}

	os.Exit(m.Run())
}

func runBinary(args []string, extraEnv ...string) (string, int) {
	cmd := exec.Command(binaryPath, args...)
	cmd.Env = append(os.Environ(), extraEnv...)
	out, _ := cmd.CombinedOutput()
	return string(out), cmd.ProcessState.ExitCode()
}

func TestVersion(t *testing.T) {
	_, code := runBinary([]string{"version"})
	if code != 0 {
		t.Errorf("exit code %d, want 0", code)
	}
}

func TestHelp(t *testing.T) {
	for _, arg := range []string{"help", "-h", "--help"} {
		t.Run(arg, func(t *testing.T) {
			_, code := runBinary([]string{arg})
			if code != 0 {
				t.Errorf("exit code %d, want 0", code)
			}
		})
	}
}

func TestNoArgs(t *testing.T) {
	cmd := exec.Command(binaryPath)
	out, _ := cmd.CombinedOutput()
	if cmd.ProcessState.ExitCode() != 0 {
		t.Errorf("exit code %d, want 0\noutput: %s", cmd.ProcessState.ExitCode(), out)
	}
}

func TestInvalidCommand(t *testing.T) {
	_, code := runBinary([]string{"invalid", "vm21"})
	if code == 0 {
		t.Error("expected non-zero exit code for invalid command")
	}
}

func TestMissingMachine(t *testing.T) {
	_, code := runBinary([]string{"restore"})
	if code == 0 {
		t.Error("expected non-zero exit code when machine is missing")
	}
}

func TestDryRun(t *testing.T) {
	tmpSrc := filepath.Join(t.TempDir(), "sources")
	os.MkdirAll(filepath.Join(tmpSrc, "project1"), 0755)
	os.MkdirAll(filepath.Join(tmpSrc, "71"), 0755)
	if err := os.WriteFile(filepath.Join(tmpSrc, "patterns.txt"), []byte("*.tmp\n"), 0644); err != nil {
		t.Fatal(err)
	}
	srcEnv := "VMRSYNC_PATH=" + tmpSrc

	tests := []struct {
		name       string
		args       []string
		env        []string
		wantOut    string
		wantNotOut string
		wantExit   int
	}{
		{
			name:     "option after folder is rejected",
			args:     []string{"restore", "vm21", "project1", "--dry-run"},
			env:      []string{srcEnv},
			wantOut:  "options must precede the command",
			wantExit: 1,
		},
		{
			name:     "option between positionals is rejected",
			args:     []string{"restore", "vm21", "--dry-run", "project1"},
			env:      []string{srcEnv},
			wantOut:  "options must precede the command",
			wantExit: 1,
		},
		{
			name:    "dry-run before command shows rsync command",
			args:    []string{"--dry-run", "restore", "vm21", "project1"},
			env:     []string{srcEnv},
			wantOut: "rsync -az",
		},
		{
			name:    "ssh port before command passed to rsync",
			args:    []string{"--dry-run", "--ssh-port", "2222", "restore", "vm21", "project1"},
			env:     []string{srcEnv},
			wantOut: "-p 2222",
		},
		{
			name:    "ssh key before command passed to rsync",
			args:    []string{"--dry-run", "--ssh-key", "/tmp/id_rsa", "backup", "vm21", "project1"},
			env:     []string{srcEnv},
			wantOut: "-i /tmp/id_rsa",
		},
		{
			name:    "verbose before command adds -v flag",
			args:    []string{"--dry-run", "--verbose", "restore", "vm21", "project1"},
			env:     []string{srcEnv},
			wantOut: " -v ",
		},
		{
			name:       "no-delete before command omits --delete",
			args:       []string{"--dry-run", "--no-delete", "backup", "vm21", "project1"},
			env:        []string{srcEnv},
			wantNotOut: "--delete",
		},
		{
			name:    "default includes --delete",
			args:    []string{"--dry-run", "backup", "vm21", "project1"},
			env:     []string{srcEnv},
			wantOut: "--delete",
		},
		{
			name:    "multiple excludes before command",
			args:    []string{"--dry-run", "--exclude", "*.log", "--exclude", "node_modules", "backup", "vm21", "project1"},
			env:     []string{srcEnv},
			wantOut: "--exclude=node_modules",
		},
		{
			name:    "default uses local root (no folder)",
			args:    []string{"--dry-run", "restore", "vm21"},
			env:     []string{srcEnv},
			wantOut: "vm21:" + tmpSrc + "/",
		},
		{
			name:    "default uses local root (with folder)",
			args:    []string{"--dry-run", "restore", "vm21", "project1"},
			env:     []string{srcEnv},
			wantOut: "vm21:" + tmpSrc + "/project1/",
		},
		{
			name:       "default does not use /vmrsync",
			args:       []string{"--dry-run", "backup", "vm21", "71"},
			env:        []string{srcEnv},
			wantNotOut: "/vmrsync",
		},
		{
			name:    "staging flag before command uses /vmrsync/sources (no folder)",
			args:    []string{"--dry-run", "--staging", "restore", "vm21"},
			env:     []string{srcEnv},
			wantOut: "vm21:/vmrsync/sources/",
		},
		{
			name:    "staging flag before command uses /vmrsync/sources (with folder)",
			args:    []string{"--dry-run", "--staging", "backup", "vm21", "71"},
			env:     []string{srcEnv},
			wantOut: "vm21:/vmrsync/sources/71/",
		},
		{
			name:     "removed mirror flag is rejected",
			args:     []string{"--dry-run", "--mirror", "backup", "vm21", "71"},
			env:      []string{srcEnv},
			wantOut:  "flag provided but not defined: -mirror",
			wantExit: 2,
		},
		{
			name:    "exclude-from patterns before command",
			args:    []string{"--dry-run", "--exclude-from", filepath.Join(tmpSrc, "patterns.txt"), "backup", "vm21", "project1"},
			env:     []string{srcEnv},
			wantOut: "--exclude=*.tmp",
		},
		{
			name:    "prepare dry-run before command",
			args:    []string{"--dry-run", "prepare", "vm21"},
			env:     []string{"VMRSYNC_SKIP_UID_CHECK=1"},
			wantOut: "ssh",
		},
		{
			name:     "prepare option after machine is rejected",
			args:     []string{"prepare", "vm21", "--dry-run"},
			env:      []string{"VMRSYNC_SKIP_UID_CHECK=1"},
			wantOut:  "options must precede the command",
			wantExit: 1,
		},
		{
			name:     "sync option after folder is rejected",
			args:     []string{"sync", "vm21", "project1", "--dry-run"},
			env:      []string{srcEnv},
			wantOut:  "options must precede the command",
			wantExit: 1,
		},
		{
			name:     "sync option before command reaches hostcheck",
			args:     []string{"--dry-run", "sync", "localhost", "project1"},
			env:      []string{srcEnv},
			wantOut:  "security error",
			wantExit: 1,
		},
		{
			name:     "status without peer rejects options",
			args:     []string{"--dry-run", "status"},
			env:      []string{srcEnv},
			wantOut:  "status without a peer takes no options",
			wantExit: 1,
		},
		{
			name:     "version rejects options",
			args:     []string{"--verbose", "version"},
			wantOut:  "version takes no options",
			wantExit: 1,
		},
		{
			name:     "help rejects options",
			args:     []string{"--verbose", "help"},
			wantOut:  "help takes no options",
			wantExit: 1,
		},
		{
			name:     "completion rejects options",
			args:     []string{"--quiet", "completion", "bash"},
			wantOut:  "completion takes no options",
			wantExit: 1,
		},
		{
			name:     "options without command",
			args:     []string{"--dry-run"},
			wantOut:  "command not specified",
			wantExit: 1,
		},
		{
			name:     "unknown command after option",
			args:     []string{"--verbose", "bogus"},
			wantOut:  "Invalid command 'bogus'",
			wantExit: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, code := runBinary(tt.args, tt.env...)
			if code != tt.wantExit {
				t.Errorf("exit code %d, want %d\noutput: %s", code, tt.wantExit, out)
			}
			if tt.wantOut != "" && !strings.Contains(out, tt.wantOut) {
				t.Errorf("output does not contain %q\noutput: %s", tt.wantOut, out)
			}
			if tt.wantNotOut != "" && strings.Contains(out, tt.wantNotOut) {
				t.Errorf("output should not contain %q\noutput: %s", tt.wantNotOut, out)
			}
		})
	}
}

func TestEffectiveRemoteRoot(t *testing.T) {
	t.Run("default uses local root", func(t *testing.T) {
		cfg := &config.AppConfig{LocalRoot: "/home/user/Sources"}
		if got := cfg.EffectiveRemoteRoot(); got != "/home/user/Sources" {
			t.Errorf("got %q, want /home/user/Sources", got)
		}
	})
	t.Run("default ignores remote override", func(t *testing.T) {
		cfg := &config.AppConfig{LocalRoot: "/home/user/Sources1", RemoteRoot: "/vmrsync/custom"}
		if got := cfg.EffectiveRemoteRoot(); got != "/home/user/Sources1" {
			t.Errorf("got %q, want /home/user/Sources1", got)
		}
	})
	t.Run("staging uses /vmrsync/basename", func(t *testing.T) {
		cfg := &config.AppConfig{Staging: true, LocalRoot: "/home/user/Sources"}
		if got := cfg.EffectiveRemoteRoot(); got != "/vmrsync/Sources" {
			t.Errorf("got %q, want /vmrsync/Sources", got)
		}
	})
	t.Run("staging override wins over derived", func(t *testing.T) {
		cfg := &config.AppConfig{Staging: true, LocalRoot: "/home/user/Sources1", RemoteRoot: "/vmrsync/custom"}
		if got := cfg.EffectiveRemoteRoot(); got != "/vmrsync/custom" {
			t.Errorf("got %q, want /vmrsync/custom", got)
		}
	})
}

func TestRunSyncStaging(t *testing.T) {
	var capturedArgs []string
	rsyncrun.ExecSSHCheck = func(args []string) error { return nil }
	rsyncrun.ExecSSH = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		capturedArgs = args
		return nil
	}
	defer rsyncrun.RestoreExecDefaults()

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "71"), 0755)

	cfg := &config.AppConfig{
		Command:   "backup",
		Machine:   "vm21",
		Folder:    "71",
		LocalRoot: dir,
		Staging:   true,
	}
	rsyncrun.RunSync(cfg)

	joined := strings.Join(capturedArgs, " ")
	wantRemote := fmt.Sprintf("vm21:/vmrsync/%s/71/", filepath.Base(dir))
	if !strings.Contains(joined, wantRemote) {
		t.Errorf("expected %q in args: %s", wantRemote, joined)
	}
}

func TestBuildSSHFlags(t *testing.T) {
	base := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10"}
	tests := []struct {
		port string
		key  string
		want []string
	}{
		{"", "", base},
		{"2222", "", append(append([]string{}, base...), "-p", "2222")},
		{"", "/tmp/id_rsa", append(append([]string{}, base...), "-i", "/tmp/id_rsa")},
		{"2222", "/tmp/id_rsa", append(append(append([]string{}, base...), "-p", "2222"), "-i", "/tmp/id_rsa")},
	}
	for _, tt := range tests {
		got := sshcli.BuildSSHFlags(tt.port, tt.key)
		if len(got) != len(tt.want) {
			t.Errorf("BuildSSHFlags(%q, %q) = %v, want %v", tt.port, tt.key, got, tt.want)
			continue
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Errorf("BuildSSHFlags(%q, %q)[%d] = %q, want %q", tt.port, tt.key, i, got[i], tt.want[i])
			}
		}
	}
}

func TestVmrsyncRoot(t *testing.T) {
	if config.VmrsyncRoot != "/vmrsync" {
		t.Errorf("VmrsyncRoot = %q, want /vmrsync", config.VmrsyncRoot)
	}
}

func TestSplitArgs(t *testing.T) {
	tests := []struct {
		input     []string
		wantPos   []string
		wantFlags []string
		wantErr   bool
	}{
		{[]string{"vm21", "project1"}, []string{"vm21", "project1"}, nil, false},
		{[]string{"--dry-run", "vm21"}, []string{"vm21"}, []string{"--dry-run"}, false},
		{[]string{"--exclude", "*.log", "backup", "vm21", "project1"}, []string{"backup", "vm21", "project1"}, []string{"--exclude", "*.log"}, false},
		{[]string{}, nil, nil, false},
		{[]string{"--dry-run"}, nil, []string{"--dry-run"}, false},
		{[]string{"vm21", "--dry-run"}, nil, nil, true},
		{[]string{"vm21", "project1", "--dry-run"}, nil, nil, true},
	}
	for _, tt := range tests {
		pos, flags, err := argv.SplitArgs(tt.input)
		if tt.wantErr {
			if err == nil {
				t.Errorf("SplitArgs(%v) expected error", tt.input)
			}
			continue
		}
		if err != nil {
			t.Errorf("SplitArgs(%v) unexpected error: %v", tt.input, err)
			continue
		}
		if len(pos) != len(tt.wantPos) {
			t.Errorf("SplitArgs(%v) positional = %v, want %v", tt.input, pos, tt.wantPos)
			continue
		}
		if len(flags) != len(tt.wantFlags) {
			t.Errorf("SplitArgs(%v) flags = %v, want %v", tt.input, flags, tt.wantFlags)
		}
	}
}

func TestExcludeFlags(t *testing.T) {
	var ef config.ExcludeFlags

	if ef.String() != "" {
		t.Errorf("empty String() = %q, want empty string", ef.String())
	}

	if err := ef.Set("*.log"); err != nil {
		t.Fatalf("Set(*.log) failed: %v", err)
	}
	if err := ef.Set("node_modules"); err != nil {
		t.Fatalf("Set(node_modules) failed: %v", err)
	}

	if len(ef) != 2 {
		t.Errorf("len = %d, want 2", len(ef))
	}
	if ef.String() != "*.log node_modules" {
		t.Errorf("String() = %q, want %q", ef.String(), "*.log node_modules")
	}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		args         []string
		command      string
		wantMachine  string
		wantFolder   string
		wantDryRun   bool
		wantPort     string
		wantKey      string
		wantVerbose  bool
		wantNoDelete bool
		wantTimeout  int
		wantStaging  bool
	}{
		{
			args:        []string{"vm21"},
			command:     "restore",
			wantMachine: "vm21",
			wantTimeout: 7200,
		},
		{
			args:        []string{"vm21", "proj"},
			command:     "restore",
			wantMachine: "vm21",
			wantFolder:  "proj",
			wantTimeout: 7200,
		},
		{
			args:        []string{"--dry-run", "vm21"},
			command:     "restore",
			wantMachine: "vm21",
			wantDryRun:  true,
			wantTimeout: 7200,
		},
		{
			args:        []string{"--ssh-port", "2222", "vm21", "proj"},
			command:     "backup",
			wantMachine: "vm21",
			wantFolder:  "proj",
			wantPort:    "2222",
			wantTimeout: 7200,
		},
		{
			args:        []string{"--ssh-key", "/tmp/id_rsa", "vm21"},
			command:     "restore",
			wantMachine: "vm21",
			wantKey:     "/tmp/id_rsa",
			wantTimeout: 7200,
		},
		{
			args:         []string{"--verbose", "--no-delete", "vm21"},
			command:      "restore",
			wantMachine:  "vm21",
			wantVerbose:  true,
			wantNoDelete: true,
			wantTimeout:  7200,
		},
		{
			args:        []string{"vm21", "a/b/c"},
			command:     "restore",
			wantMachine: "vm21",
			wantFolder:  "a/b/c",
			wantTimeout: 7200,
		},
		{
			args:        []string{"--timeout-seconds", "0", "vm21"},
			command:     "backup",
			wantMachine: "vm21",
			wantTimeout: 0,
		},
		{
			args:        []string{"--staging", "vm21"},
			command:     "restore",
			wantMachine: "vm21",
			wantStaging: true,
			wantTimeout: 7200,
		},
	}

	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			cfg := cli.ParseSyncArgs(tt.command, tt.args)
			if cfg.Machine != tt.wantMachine {
				t.Errorf("Machine = %q, want %q", cfg.Machine, tt.wantMachine)
			}
			if cfg.Folder != tt.wantFolder {
				t.Errorf("Folder = %q, want %q", cfg.Folder, tt.wantFolder)
			}
			if cfg.DryRun != tt.wantDryRun {
				t.Errorf("DryRun = %v, want %v", cfg.DryRun, tt.wantDryRun)
			}
			if cfg.SSHPort != tt.wantPort {
				t.Errorf("SSHPort = %q, want %q", cfg.SSHPort, tt.wantPort)
			}
			if cfg.SSHKey != tt.wantKey {
				t.Errorf("SSHKey = %q, want %q", cfg.SSHKey, tt.wantKey)
			}
			if cfg.Verbose != tt.wantVerbose {
				t.Errorf("Verbose = %v, want %v", cfg.Verbose, tt.wantVerbose)
			}
			if cfg.NoDelete != tt.wantNoDelete {
				t.Errorf("NoDelete = %v, want %v", cfg.NoDelete, tt.wantNoDelete)
			}
			if cfg.TimeoutSeconds != tt.wantTimeout {
				t.Errorf("TimeoutSeconds = %v, want %v", cfg.TimeoutSeconds, tt.wantTimeout)
			}
			if cfg.Staging != tt.wantStaging {
				t.Errorf("Staging = %v, want %v", cfg.Staging, tt.wantStaging)
			}
		})
	}
}

func TestSetupEnvironment(t *testing.T) {
	t.Run("default uses home/Sources", func(t *testing.T) {
		os.Unsetenv("VMRSYNC_PATH")
		cfg := &config.AppConfig{}
		rsyncrun.SetupEnvironment(cfg)
		if cfg.LocalRoot == "" {
			t.Error("LocalRoot should not be empty")
		}
		if !strings.HasSuffix(cfg.LocalRoot, "Sources") {
			t.Errorf("LocalRoot %q should end with 'Sources'", cfg.LocalRoot)
		}
	})
	t.Run("override via env", func(t *testing.T) {
		os.Setenv("VMRSYNC_PATH", "/custom/path")
		defer os.Unsetenv("VMRSYNC_PATH")
		cfg := &config.AppConfig{}
		rsyncrun.SetupEnvironment(cfg)
		if cfg.LocalRoot != "/custom/path" {
			t.Errorf("LocalRoot = %q, want /custom/path", cfg.LocalRoot)
		}
	})
}

func TestCheckRemoteDirExists(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		var capturedArgs []string
		rsyncrun.ExecSSHCheck = func(args []string) error {
			capturedArgs = args
			return nil
		}
		defer rsyncrun.RestoreExecDefaults()

		cfg := &config.AppConfig{Machine: "vm21", SSHPort: "2222", SSHKey: "/tmp/id_rsa"}
		rsyncrun.CheckRemoteDirExists(cfg)

		joined := strings.Join(capturedArgs, " ")
		for _, want := range []string{"BatchMode=yes", "-p 2222", "-i /tmp/id_rsa", "vm21", "test -d"} {
			if !strings.Contains(joined, want) {
				t.Errorf("expected %q in args: %v", want, capturedArgs)
			}
		}
	})
}

func TestRunPrepareSelectedRemoteRoot(t *testing.T) {
	t.Setenv("VMRSYNC_SKIP_UID_CHECK", "1")
	var capturedArgs []string
	rsyncrun.ExecSSH = func(args []string) error {
		capturedArgs = args
		return nil
	}
	defer rsyncrun.RestoreExecDefaults()

	prepare.RunForRoot([]string{"vm21"}, "/vmrsync/Sources1")

	joined := strings.Join(capturedArgs, " ")
	for _, want := range []string{"sudo mkdir -p", "mkdir -p '/vmrsync/Sources1'", "chown ", "'/vmrsync/Sources1'"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected %q in ssh args: %s", want, joined)
		}
	}
}

func TestRootSelectionBinary(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"Sources", "Sources1", "Sources2"} {
		dir := filepath.Join(home, name, "project1")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	baseEnv := []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"VMRSYNC_SKIP_UID_CHECK=1",
	}

	t.Run("root 1 dry-run restore uses local absolute path", func(t *testing.T) {
		out, code := runBinary([]string{"--root", "1", "--dry-run", "restore", "vm21", "project1"}, baseEnv...)
		if code != 0 {
			t.Fatalf("exit=%d output=%s", code, out)
		}
		want := "vm21:" + filepath.Join(home, "Sources1", "project1") + "/"
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
		if strings.Contains(out, "/vmrsync/") {
			t.Errorf("default mode should not use /vmrsync:\n%s", out)
		}
	})
	t.Run("root 1 staging uses /vmrsync/Sources1", func(t *testing.T) {
		out, code := runBinary([]string{"--root", "1", "--staging", "--dry-run", "restore", "vm21", "project1"}, baseEnv...)
		if code != 0 {
			t.Fatalf("exit=%d output=%s", code, out)
		}
		for _, want := range []string{
			filepath.Join(home, "Sources1", "project1"),
			"vm21:/vmrsync/Sources1/project1/",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("output missing %q:\n%s", want, out)
			}
		}
	})
	t.Run("root 2 staging uses /vmrsync/Sources2", func(t *testing.T) {
		out, code := runBinary([]string{"--root", "2", "--staging", "--dry-run", "restore", "vm21", "project1"}, baseEnv...)
		if code != 0 || !strings.Contains(out, "vm21:/vmrsync/Sources2/project1/") {
			t.Fatalf("exit=%d output=%s", code, out)
		}
	})
	t.Run("root 0 maps to Sources", func(t *testing.T) {
		out, code := runBinary([]string{"--root", "0", "--dry-run", "restore", "vm21", "project1"}, baseEnv...)
		want := "vm21:" + filepath.Join(home, "Sources", "project1") + "/"
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("exit=%d output=%s", code, out)
		}
	})
	t.Run("root value Sources1", func(t *testing.T) {
		out, code := runBinary([]string{"--root", "Sources1", "--dry-run", "restore", "vm21", "project1"}, baseEnv...)
		want := "vm21:" + filepath.Join(home, "Sources1", "project1") + "/"
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("exit=%d output=%s", code, out)
		}
	})
	t.Run("root equals path", func(t *testing.T) {
		out, code := runBinary([]string{"--root=" + filepath.Join(home, "Sources2"), "--dry-run", "restore", "vm21", "project1"}, baseEnv...)
		want := "vm21:" + filepath.Join(home, "Sources2", "project1") + "/"
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("exit=%d output=%s", code, out)
		}
	})
	t.Run("short -r s2", func(t *testing.T) {
		out, code := runBinary([]string{"-r", "2", "--dry-run", "restore", "vm21", "project1"}, baseEnv...)
		want := "vm21:" + filepath.Join(home, "Sources2", "project1") + "/"
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("exit=%d output=%s", code, out)
		}
	})
	t.Run("status without peer uses selected root", func(t *testing.T) {
		out, code := runBinary([]string{"--root", "1", "status"}, baseEnv...)
		if code != 0 {
			t.Fatalf("exit=%d output=%s", code, out)
		}
		if !strings.Contains(out, "Local root:    "+filepath.Join(home, "Sources1")) {
			t.Errorf("status output:\n%s", out)
		}
	})
	t.Run("prepare selected root", func(t *testing.T) {
		out, code := runBinary([]string{"--root", "1", "--dry-run", "prepare", "vm21"}, baseEnv...)
		if code != 0 {
			t.Fatalf("exit=%d output=%s", code, out)
		}
		if !strings.Contains(out, "mkdir -p '/vmrsync/Sources1'") {
			t.Errorf("prepare output:\n%s", out)
		}
	})
	t.Run("two selectors rejected", func(t *testing.T) {
		out, code := runBinary([]string{"--root", "1", "--root", "2", "--dry-run", "restore", "vm21", "project1"}, baseEnv...)
		if code == 0 || !strings.Contains(out, "only one root selector is allowed") {
			t.Errorf("exit=%d output=%s", code, out)
		}
	})
	t.Run("root missing value rejected", func(t *testing.T) {
		out, code := runBinary([]string{"--root", "--dry-run", "restore", "vm21", "project1"}, baseEnv...)
		if code == 0 || !strings.Contains(out, "--root requires a value") {
			t.Errorf("exit=%d output=%s", code, out)
		}
	})
	t.Run("version rejects root selector", func(t *testing.T) {
		out, code := runBinary([]string{"--root", "1", "version"}, baseEnv...)
		if code == 0 || !strings.Contains(out, "version takes no options") {
			t.Errorf("exit=%d output=%s", code, out)
		}
	})
	t.Run("status without peer rejects extra options with selector", func(t *testing.T) {
		out, code := runBinary([]string{"--root", "1", "--dry-run", "status"}, baseEnv...)
		if code == 0 || !strings.Contains(out, "status without a peer takes no options") {
			t.Errorf("exit=%d output=%s", code, out)
		}
	})
	t.Run("removed shorthand flag rejected", func(t *testing.T) {
		out, code := runBinary([]string{"--s1", "--dry-run", "restore", "vm21", "project1"}, baseEnv...)
		if code == 0 || !strings.Contains(out, "flag provided but not defined") {
			t.Errorf("exit=%d output=%s", code, out)
		}
	})
}

func TestRunPrepare(t *testing.T) {
	t.Setenv("VMRSYNC_SKIP_UID_CHECK", "1")

	t.Run("executes ssh with remote mkdir", func(t *testing.T) {
		var capturedArgs []string
		rsyncrun.ExecSSH = func(args []string) error {
			capturedArgs = args
			return nil
		}
		defer rsyncrun.RestoreExecDefaults()

		prepare.Run([]string{"vm21"})

		joined := strings.Join(capturedArgs, " ")
		uid := fmt.Sprintf("%d", os.Getuid())
		gid := fmt.Sprintf("%d", os.Getgid())
		wantChown := fmt.Sprintf("chown %s:%s", uid, gid)
		for _, want := range []string{"vm21", "sudo mkdir -p", wantChown} {
			if !strings.Contains(joined, want) {
				t.Errorf("expected %q in ssh args: %s", want, joined)
			}
		}
	})

	t.Run("dry-run does not call ssh", func(t *testing.T) {
		called := false
		rsyncrun.ExecSSH = func(args []string) error {
			called = true
			return nil
		}
		defer rsyncrun.RestoreExecDefaults()

		prepare.Run([]string{"--dry-run", "vm21"})

		if called {
			t.Error("ExecSSH should not be called in dry-run mode")
		}
	})

	t.Run("ssh port and key forwarded", func(t *testing.T) {
		var capturedArgs []string
		rsyncrun.ExecSSH = func(args []string) error {
			capturedArgs = args
			return nil
		}
		defer rsyncrun.RestoreExecDefaults()

		prepare.Run([]string{"--ssh-port", "2222", "--ssh-key", "/tmp/id_rsa", "vm21"})

		joined := strings.Join(capturedArgs, " ")
		for _, want := range []string{"-p 2222", "-i /tmp/id_rsa"} {
			if !strings.Contains(joined, want) {
				t.Errorf("expected %q in ssh args: %s", want, joined)
			}
		}
	})
}

func TestRunSyncDryRun(t *testing.T) {
	called := false
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		called = true
		return nil
	}
	defer rsyncrun.RestoreExecDefaults()

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "proj"), 0755)

	cfg := &config.AppConfig{
		Command:   "restore",
		Machine:   "vm21",
		Folder:    "proj",
		DryRun:    true,
		LocalRoot: dir,
	}
	rsyncrun.RunSync(cfg)

	if called {
		t.Error("ExecRsync should not be called in dry-run mode")
	}
}

func TestRunSyncRestore(t *testing.T) {
	var capturedArgs []string
	rsyncrun.ExecSSHCheck = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		capturedArgs = args
		return nil
	}
	defer rsyncrun.RestoreExecDefaults()

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "proj"), 0755)

	cfg := &config.AppConfig{
		Command:   "restore",
		Machine:   "vm21",
		Folder:    "proj",
		LocalRoot: dir,
	}
	rsyncrun.RunSync(cfg)

	joined := strings.Join(capturedArgs, " ")
	wantRemote := fmt.Sprintf("vm21:%s/proj/", dir)
	for _, want := range []string{wantRemote, "--delete"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected %q in rsync args: %s", want, joined)
		}
	}
}

func TestRunSyncBackup(t *testing.T) {
	var capturedArgs []string
	rsyncrun.ExecSSHCheck = func(args []string) error { return nil }
	rsyncrun.ExecSSH = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		capturedArgs = args
		return nil
	}
	defer rsyncrun.RestoreExecDefaults()

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "proj"), 0755)

	cfg := &config.AppConfig{
		Command:   "backup",
		Machine:   "vm21",
		Folder:    "proj",
		LocalRoot: dir,
	}
	rsyncrun.RunSync(cfg)

	wantRemote := fmt.Sprintf("vm21:%s/proj/", dir)
	if !strings.Contains(strings.Join(capturedArgs, " "), wantRemote) {
		t.Errorf("expected %q in rsync args: %v", wantRemote, capturedArgs)
	}
}

func TestRunSyncStagingBackup(t *testing.T) {
	var capturedArgs []string
	rsyncrun.ExecSSHCheck = func(args []string) error { return nil }
	rsyncrun.ExecSSH = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		capturedArgs = args
		return nil
	}
	defer rsyncrun.RestoreExecDefaults()

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "proj"), 0755)

	cfg := &config.AppConfig{
		Command:   "backup",
		Machine:   "vm21",
		Folder:    "proj",
		LocalRoot: dir,
		Staging:   true,
	}
	rsyncrun.RunSync(cfg)

	wantRemote := fmt.Sprintf("vm21:/vmrsync/%s/proj/", filepath.Base(dir))
	if !strings.Contains(strings.Join(capturedArgs, " "), wantRemote) {
		t.Errorf("expected %q in rsync args: %v", wantRemote, capturedArgs)
	}
}

func TestRunSyncNoDelete(t *testing.T) {
	var capturedArgs []string
	rsyncrun.ExecSSHCheck = func(args []string) error { return nil }
	rsyncrun.ExecSSH = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		capturedArgs = args
		return nil
	}
	defer rsyncrun.RestoreExecDefaults()

	dir := t.TempDir()
	cfg := &config.AppConfig{
		Command:   "backup",
		Machine:   "vm21",
		LocalRoot: dir,
		NoDelete:  true,
	}
	rsyncrun.RunSync(cfg)

	for _, arg := range capturedArgs {
		if arg == "--delete" {
			t.Errorf("--delete should not be present when NoDelete=true; args: %v", capturedArgs)
		}
	}
}

func TestRunSyncSSHOptions(t *testing.T) {
	var capturedArgs []string
	rsyncrun.ExecSSHCheck = func(args []string) error { return nil }
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error {
		capturedArgs = args
		return nil
	}
	defer rsyncrun.RestoreExecDefaults()

	dir := t.TempDir()
	cfg := &config.AppConfig{
		Command:   "restore",
		Machine:   "vm21",
		LocalRoot: dir,
		SSHPort:   "2222",
		SSHKey:    "/tmp/id_rsa",
	}
	rsyncrun.RunSync(cfg)

	joined := strings.Join(capturedArgs, " ")
	if !strings.Contains(joined, "-e") || !strings.Contains(joined, "-p 2222") {
		t.Errorf("expected SSH options in rsync args: %s", joined)
	}
	if !strings.Contains(joined, "--protect-args") {
		t.Errorf("expected --protect-args in rsync args: %s", joined)
	}
}

func TestRunSyncMkpathFallbackBackup(t *testing.T) {
	rsyncrun.MkpathProbeOnce = sync.Once{}
	rsyncrun.RsyncHelpOutput = func() ([]byte, error) { return []byte("rsync help without mkpath"), nil }

	var sshCalled bool
	rsyncrun.ExecSSHCheck = func(args []string) error { return nil }
	rsyncrun.ExecSSH = func(args []string) error {
		sshCalled = true
		return nil
	}
	rsyncrun.ExecRsync = func(ctx context.Context, args []string) error { return nil }
	defer func() {
		rsyncrun.RestoreExecDefaults()
		rsyncrun.RestoreRsyncProbe()
	}()

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "proj"), 0755)

	cfg := &config.AppConfig{
		Command:   "backup",
		Machine:   "vm21",
		Folder:    "proj",
		LocalRoot: dir,
	}
	rsyncrun.RunSync(cfg)
	if !sshCalled {
		t.Fatal("expected ExecSSH to be called to mkdir -p remote path when --mkpath unsupported")
	}
}

func TestCheckLocalDirExists_existing(t *testing.T) {
	dir := t.TempDir()
	rsyncrun.CheckLocalDirExists(dir)
}

func TestShowUsage(t *testing.T) {
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w

	usage.Print()

	w.Close()
	os.Stdout = orig
	r.Close()
}

func TestSyncHostSafetyAndParsing(t *testing.T) {
	root := t.TempDir()
	env := "VMRSYNC_PATH=" + root
	t.Run("sync rejects localhost", func(t *testing.T) {
		out, code := runBinary([]string{"sync", "localhost", "proj"}, env)
		if code == 0 || !strings.Contains(out, "security error") {
			t.Errorf("exit=%d output=%s", code, out)
		}
	})
	t.Run("status peer rejects localhost", func(t *testing.T) {
		out, code := runBinary([]string{"status", "localhost"}, env)
		if code == 0 || !strings.Contains(out, "security error") {
			t.Errorf("exit=%d output=%s", code, out)
		}
	})
	t.Run("sync missing machine", func(t *testing.T) {
		_, code := runBinary([]string{"sync"}, env)
		if code == 0 {
			t.Error("expected non-zero exit without machine")
		}
	})
	t.Run("parse sync flags", func(t *testing.T) {
		cfg := cli.ParseSyncArgs("sync", []string{"--staging", "--no-delete", "vm21", "proj"})
		if cfg.Command != "sync" || cfg.Machine != "vm21" || cfg.Folder != "proj" || !cfg.Staging || !cfg.NoDelete {
			t.Errorf("ParseSyncArgs = %+v", cfg)
		}
	})
}

func TestStatusLocalBinary(t *testing.T) {
	root := t.TempDir()
	xdg := t.TempDir()
	out, code := runBinary([]string{"status"}, "VMRSYNC_PATH="+root, "XDG_STATE_HOME="+xdg)
	if code != 0 {
		t.Fatalf("exit=%d output=%s", code, out)
	}
	for _, want := range []string{
		"Local root:    " + root,
		"Sync baselines: none",
		"Git repositories: none",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestHelpListsSyncAndStatus(t *testing.T) {
	out, code := runBinary([]string{"help"})
	if code != 0 {
		t.Fatalf("exit=%d", code)
	}
	for _, want := range []string{"  sync ", "  status ", "--staging"} {
		if !strings.Contains(out, want) {
			t.Errorf("help missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "--mirror") {
		t.Errorf("help should not mention removed --mirror flag:\n%s", out)
	}
}
