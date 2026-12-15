package config

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var homeDir string

func TestMain(m *testing.M) {
	var err error
	homeDir, err = os.UserHomeDir()
	if err != nil {
		log.Fatalf("Failed to get home directory: %v", err)
	}

	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

func TestLoadConfig(t *testing.T) {
	testConfig := `
onSessionEnd: ask
work:
  duration: 31m
  title: custom work
`

	cfg := writeAndLoadConfig(t, testConfig)

	assert.Equal(t, "ask", cfg.OnSessionEnd, "OnSessionEnd should be 'ask'")
	assert.Equal(t, 31*time.Minute, cfg.Work.Duration, "Work duration should be 31 minutes")
	assert.Equal(t, "custom work", cfg.Work.Title, "Work title should be 'custom work'")
}

func TestLoadConfigDefaults(t *testing.T) {
	// load an empty config file: the built-in defaults should fill it in
	cfg := writeAndLoadConfig(t, "")

	defaults := getDefaultConfig(t)
	assertConfigMatches(t, defaults, cfg)
}

func TestLoadConfigPartialUpdate(t *testing.T) {
	partialConfig := `
onSessionEnd: quit
work:
  duration: 30m
  title: custom work
asciiArt:
  color: "#FF0000"
longBreak:
  after: 3
`

	cfg := writeAndLoadConfig(t, partialConfig)

	// test overridden values
	assert.Equal(t, "quit", cfg.OnSessionEnd, "OnSessionEnd should be 'quit'")
	assert.Equal(t, 30*time.Minute, cfg.Work.Duration, "Work duration should be 30 minutes")
	assert.Equal(t, "custom work", cfg.Work.Title, "Work title should be 'custom work'")
	assert.Equal(t, "#FF0000", cfg.ASCIIArt.Color, "ASCII art color should be '#FF0000'")
	assert.Equal(t, 3, cfg.LongBreak.After, "Long break should be after 3 sessions")

	defaults := getDefaultConfig(t)

	// test default values
	assert.Equal(t, defaults.Break.Duration, cfg.Break.Duration)
	assert.Equal(t, defaults.Break.Title, cfg.Break.Title)
	assert.Equal(t, defaults.Work.Notification.Title, cfg.Work.Notification.Title)
	assert.Equal(t, defaults.ASCIIArt.Enabled, cfg.ASCIIArt.Enabled)
	assert.Equal(t, defaults.ASCIIArt.Font, cfg.ASCIIArt.Font)
}

func TestLoadConfigThenCommands(t *testing.T) {
	configYAML := `
work:
  then:
    - ["echo", "Work session completed"]
    - ["osascript", "-e", "display notification \"Break time!\""]
    - ["python", "~/scripts/work-done.py"]
`

	cfg := writeAndLoadConfig(t, configYAML)

	// Test work then commands
	expectedThen := [][]string{
		{"echo", "Work session completed"},
		{"osascript", "-e", "display notification \"Break time!\""},
		{"python", homeDir + "/scripts/work-done.py"},
	}
	assert.Equal(t, expectedThen, cfg.Work.Then, "Work then commands should match")
}

func TestLoadConfigAllFieldsComprehensive(t *testing.T) {
	configYAML := `
onSessionEnd: start
asciiArt:
  enabled: true
  font: ansi
  color: "#FF5733"
work:
  duration: 45m
  title: Deep work session
  notification:
    enabled: true
    urgent: true
    title: Work Complete! 🎉
    message: Time for a well-deserved break
    icon: C:\User\image.svg
  then:
    - [echo, "work completed"]
    - [notify-send, "Break time!"]
break:
  duration: 15m
  title: Relaxation break
  notification:
    enabled: false
    urgent: true
    title: Break Over! 😴
    message: Back to productive work
    icon: /abs/path/break-icon.png
  then:
    - ["echo", "break finished"]
longBreak:
  enabled: false
  after: 1
  duration: 16m
`

	cfg := writeAndLoadConfig(t, configYAML)

	// main config
	assert.Equal(t, "start", cfg.OnSessionEnd, "OnSessionEnd should be 'start'")

	// ASCII art
	assert.True(t, cfg.ASCIIArt.Enabled, "ASCII art should be enabled")
	assert.Equal(t, "ansi", cfg.ASCIIArt.Font, "ASCII art font should be 'ansi'")
	assert.Equal(t, "#FF5733", cfg.ASCIIArt.Color, "ASCII art color should be '#FF5733")

	// work task
	assert.Equal(t, 45*time.Minute, cfg.Work.Duration, "Work duration should be 45 minutes")
	assert.Equal(t, "Deep work session", cfg.Work.Title, "Work title should match")
	expectedWorkThen := [][]string{{"echo", "work completed"}, {"notify-send", "Break time!"}}
	assert.Equal(t, expectedWorkThen, cfg.Work.Then, "Work then commands should match")

	// work notification
	assert.True(t, cfg.Work.Notification.Enabled, "Work notification should be enabled")
	assert.True(t, cfg.Work.Notification.Urgent, "Work notification should be urgent")
	assert.Equal(t, "Work Complete! 🎉", cfg.Work.Notification.Title, "Work notification title should match")
	assert.Equal(t, "Time for a well-deserved break", cfg.Work.Notification.Message, "Work notification message should match")
	assert.Equal(t, `C:\User\image.svg`, cfg.Work.Notification.Icon, "Work notification icon should be expanded")

	// break task
	assert.Equal(t, 15*time.Minute, cfg.Break.Duration, "Break duration should be 15 minutes")
	assert.Equal(t, "Relaxation break", cfg.Break.Title, "Break title should match")
	expectedBreakThen := [][]string{{"echo", "break finished"}}
	assert.Equal(t, expectedBreakThen, cfg.Break.Then, "Break then commands should match")

	// break notification
	assert.False(t, cfg.Break.Notification.Enabled, "Break notification should be disabled")
	assert.True(t, cfg.Break.Notification.Urgent, "Break notification should be urgent")
	assert.Equal(t, "Break Over! 😴", cfg.Break.Notification.Title, "Break notification title should match")
	assert.Equal(t, "Back to productive work", cfg.Break.Notification.Message, "Break notification message should match")
	assert.Equal(t, "/abs/path/break-icon.png", cfg.Break.Notification.Icon, "Break notification icon should match")

	// long break
	assert.False(t, cfg.LongBreak.Enabled, "Long break should be disabled")
	assert.Equal(t, 1, cfg.LongBreak.After, "Long break should be after 1 session")
	assert.Equal(t, 16*time.Minute, cfg.LongBreak.Duration, "Long break duration should be 16 minutes")
}

func TestConfigTask(t *testing.T) {
	cfg := Config{
		Work:  Task{Title: "work"},
		Break: Task{Title: "break"},
	}

	assert.Equal(t, "work", cfg.Task(WorkTask).Title)
	assert.Equal(t, "break", cfg.Task(BreakTask).Title)

	// the returned pointer addresses the config's own task
	assert.Same(t, &cfg.Work, cfg.Task(WorkTask))
	assert.Same(t, &cfg.Break, cfg.Task(BreakTask))
}

func TestGetConfigFileMissing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("getConfigDir uses os.UserConfigDir on windows")
	}

	// point the user config directory at an empty directory
	t.Setenv("HOME", t.TempDir())

	_, err := getConfigFile()

	assert.EqualError(t, err, "config file not found")
	assert.NotContains(t, err.Error(), "%!w")
}

func TestExpandPath(t *testing.T) {
	testCases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "should expand tilde at start of path",
			input: "~/my/icon.png",
			want:  homeDir + "/my/icon.png",
		},
		{
			name:  "should leave absolute unix path unchanged",
			input: "/some/file.txt",
			want:  "/some/file.txt",
		},
		{
			name:  "should leave windows absolute path unchanged",
			input: `C:\Users\user\image.svg`,
			want:  `C:\Users\user\image.svg`,
		},
		{
			name:  "should leave empty path unchanged",
			input: "",
			want:  "",
		},
		{
			name:  "should expand tilde with trailing slash to home directory",
			input: "~/",
			want:  homeDir,
		},
		{
			name:  "should not expand standalone tilde without slash",
			input: "~",
			want:  "~",
		},
		{
			name:  "should not expand tilde when part of filename",
			input: "~file",
			want:  "~file",
		},
		{
			name:  "should expand tilde in nested directory structure",
			input: "~/documents/projects/pomo/config.yml",
			want:  homeDir + "/documents/projects/pomo/config.yml",
		},
		{
			name:  "should leave relative path unchanged",
			input: "./config/file.yml",
			want:  "./config/file.yml",
		},
		{
			name:  "should not expand tilde in middle of path",
			input: "/path/~user/file.txt",
			want:  "/path/~user/file.txt",
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			result := expandPath(tt.input, homeDir)
			assert.Equal(t, tt.want, result, "Path expansion result mismatch for input: %s", tt.input)
		})
	}
}

// writeAndLoadConfig writes contents to a temporary config file and loads it.
func writeAndLoadConfig(t *testing.T, contents string) Config {
	t.Helper()

	path := filepath.Join(t.TempDir(), ConfigFile)
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o644), "failed to write test config")

	return loadConfigFile(t, path)
}

// loadConfigFile assembles the loader and reads one explicit file, mirroring
// what Load does after it resolves a path.
func loadConfigFile(t *testing.T, path string) Config {
	t.Helper()

	v := viper.New()
	setDefaults(v)
	v.SetConfigFile(path)

	cfg, err := load(v)
	require.NoError(t, err, "failed to load config")

	return cfg
}

// getDefaultConfig returns the config produced by the built-in defaults alone.
func getDefaultConfig(t *testing.T) Config {
	t.Helper()

	v := viper.New()
	setDefaults(v)

	var cfg Config
	require.NoError(t, v.Unmarshal(&cfg), "failed to unmarshal default config")

	return cfg
}

// assertConfigMatches validates all fields between expected and actual config
func assertConfigMatches(t *testing.T, expected Config, actual Config) {
	t.Helper()

	// main config assertion
	assert.Equal(t, expected.OnSessionEnd, actual.OnSessionEnd)

	// ASCII Art assertions
	assert.Equal(t, expected.ASCIIArt.Enabled, actual.ASCIIArt.Enabled)
	assert.Equal(t, expected.ASCIIArt.Font, actual.ASCIIArt.Font)
	assert.Equal(t, expected.ASCIIArt.Color, actual.ASCIIArt.Color)

	// work task assertions
	assert.Equal(t, expected.Work.Duration, actual.Work.Duration)
	assert.Equal(t, expected.Work.Title, actual.Work.Title)
	assert.Equal(t, expected.Work.Then, actual.Work.Then)

	// work notification assertions
	assert.Equal(t, expected.Work.Notification.Enabled, actual.Work.Notification.Enabled)
	assert.Equal(t, expected.Work.Notification.Title, actual.Work.Notification.Title)
	assert.Equal(t, expected.Work.Notification.Message, actual.Work.Notification.Message)

	// handle path expansion for icon paths
	expectedWorkIcon := expandPath(expected.Work.Notification.Icon, homeDir)
	assert.Equal(t, expectedWorkIcon, actual.Work.Notification.Icon)

	// break task assertions
	assert.Equal(t, expected.Break.Duration, actual.Break.Duration)
	assert.Equal(t, expected.Break.Title, actual.Break.Title)
	assert.Equal(t, expected.Break.Then, actual.Break.Then)

	// break notification assertions
	assert.Equal(t, expected.Break.Notification.Enabled, actual.Break.Notification.Enabled)
	assert.Equal(t, expected.Break.Notification.Title, actual.Break.Notification.Title)
	assert.Equal(t, expected.Break.Notification.Message, actual.Break.Notification.Message)

	// handle path expansion for icon paths
	expectedBreakIcon := expandPath(expected.Break.Notification.Icon, homeDir)
	assert.Equal(t, expectedBreakIcon, actual.Break.Notification.Icon)
}
