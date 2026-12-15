// Package config loads, stores, and
// provides default values for work and break tasks.
package config

import (
	_ "embed"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Bahaaio/pomo/ui/ascii"
	"github.com/Bahaaio/pomo/ui/colors"
	"github.com/spf13/viper"
)

const (
	AppName    = "pomo"
	ConfigFile = "pomo.yaml"
)

type Notification struct {
	Enabled bool
	Urgent  bool
	Title   string
	Message string
	Icon    string
}

type Task struct {
	Title        string
	Duration     time.Duration
	Then         [][]string
	Notification Notification
}

type LongBreak struct {
	Enabled  bool
	After    int
	Duration time.Duration
}

type ASCIIArt struct {
	Enabled bool
	Font    string
	Color   string
}

type Config struct {
	OnSessionEnd string
	ASCIIArt     ASCIIArt
	Work         Task
	Break        Task
	LongBreak    LongBreak
}

var (
	//go:embed pomo.png
	Icon []byte

	DefaultConfig = map[string]any{
		"onSessionEnd": "ask",
		"asciiArt": map[string]any{
			"enabled": true,
			"font":    ascii.DefaultFont,
			"color":   colors.TimerFg,
		},
		"work": map[string]any{
			"duration": 25 * time.Minute,
			"title":    "work session",
			"notification": map[string]any{
				"enabled": true,
				"urgent":  false,
				"title":   "work finished 🎉",
				"message": "time to take a break!",
			},
		},
		"break": map[string]any{
			"duration": 5 * time.Minute,
			"title":    "break session",
			"notification": map[string]any{
				"enabled": true,
				"urgent":  false,
				"title":   "break over 😴",
				"message": "back to work!",
			},
		},
		"longBreak": map[string]any{
			"enabled":  true,
			"after":    4,
			"duration": 15 * time.Minute,
		},
	}
)

// Load reads the configuration from the repository-local file or the user
// config directory, falling back to defaults when no file is found.
func Load() (Config, error) {
	log.Println("loading config")

	v := viper.New()
	setDefaults(v)

	configFile, err := getConfigFile()
	if err != nil {
		log.Println("no config file found, using defaults:", err)
		return decode(v)
	}

	log.Println("using config file:", configFile)
	v.SetConfigFile(configFile)

	if err := v.ReadInConfig(); err != nil {
		return Config{}, fmt.Errorf("%s: %w", configFile, err)
	}
	log.Println("read config:", v.ConfigFileUsed())

	return decode(v)
}

// decode turns an already-read viper instance into a Config.
func decode(v *viper.Viper) (Config, error) {
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, err
	}
	log.Println("unmarshaled config:", cfg)

	if err := validate(cfg); err != nil {
		return Config{}, err
	}

	homedir, err := os.UserHomeDir()
	if err != nil {
		return Config{}, fmt.Errorf("could not get user home directory: %w; please ensure $HOME is set correctly", err)
	}

	// expand notification icon paths
	cfg.Work.Notification.Icon = expandPath(cfg.Work.Notification.Icon, homedir)
	cfg.Break.Notification.Icon = expandPath(cfg.Break.Notification.Icon, homedir)

	// expand post command paths
	cfg.Work.Then = expandCommands(cfg.Work.Then, homedir)
	cfg.Break.Then = expandCommands(cfg.Break.Then, homedir)

	return cfg, nil
}

func setDefaults(v *viper.Viper) {
	for key, value := range DefaultConfig {
		v.SetDefault(key, value)
	}
}

func validate(cfg Config) error {
	if cfg.LongBreak.After <= 0 {
		return fmt.Errorf("longBreak.after must be greater than 0, got %d", cfg.LongBreak.After)
	}

	return nil
}

// returns the path to the config file if it exists
func getConfigFile() (string, error) {
	// check current directory
	if _, err := os.Stat(ConfigFile); err == nil {
		return ConfigFile, nil
	}

	// check config directory
	configDir, err := getConfigDir()
	if err != nil {
		return "", fmt.Errorf("config file not found: %w", err)
	}

	configPath := filepath.Join(configDir, ConfigFile)
	if _, err := os.Stat(configPath); err == nil {
		return configPath, nil
	}

	return "", errors.New("config file not found")
}

// returns the config directory for the app
func getConfigDir() (string, error) {
	var dir string

	// on linux and macOS, use ~/.config
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		dir = os.Getenv("HOME")
		if dir == "" {
			return "", errors.New("$HOME is not defined")
		}

		dir = filepath.Join(dir, ".config")
	} else {
		// on other OSes, use the standard user config directory
		var err error
		dir, err = os.UserConfigDir()
		if err != nil {
			return "", err
		}
	}

	return filepath.Join(dir, AppName), nil
}

// expands tilde in command arguments to the user's home directory
func expandCommands(commands [][]string, homeDir string) [][]string {
	if len(commands) == 0 || commands == nil {
		return commands
	}

	expanded := make([][]string, len(commands))

	for i, cmd := range commands {
		expanded[i] = make([]string, len(cmd))

		for j, arg := range cmd {
			expanded[i][j] = expandPath(arg, homeDir)
		}
	}

	return expanded
}

// expands tilde to the user's home directory
func expandPath(path, homeDir string) string {
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(homeDir, path[2:])
	}

	return path
}
