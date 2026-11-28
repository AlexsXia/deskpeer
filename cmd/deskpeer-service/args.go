package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"syngnat.top/deskpeer/internal/autostart"
)

type serviceConfig struct {
	AgentPath  string
	ConfigPath string
}

func parseServiceArgs(args []string) (serviceConfig, error) {
	var cfg serviceConfig
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--agent" || arg == "-agent":
			if i+1 >= len(args) {
				return serviceConfig{}, errors.New("--agent requires a path")
			}
			cfg.AgentPath = args[i+1]
			i++
		case strings.HasPrefix(arg, "--agent="):
			cfg.AgentPath = strings.TrimPrefix(arg, "--agent=")
		case arg == "--config" || arg == "-config":
			if i+1 >= len(args) {
				return serviceConfig{}, errors.New("--config requires a path")
			}
			cfg.ConfigPath = args[i+1]
			i++
		case strings.HasPrefix(arg, "--config="):
			cfg.ConfigPath = strings.TrimPrefix(arg, "--config=")
		default:
			return serviceConfig{}, fmt.Errorf("unknown argument %q", arg)
		}
	}
	cfg.AgentPath = strings.TrimSpace(cfg.AgentPath)
	cfg.ConfigPath = strings.TrimSpace(cfg.ConfigPath)
	if cfg.AgentPath == "" || cfg.ConfigPath == "" {
		return serviceConfig{}, errors.New("--agent and --config are required")
	}
	var err error
	if cfg.AgentPath, err = filepath.Abs(cfg.AgentPath); err != nil {
		return serviceConfig{}, err
	}
	if cfg.ConfigPath, err = filepath.Abs(cfg.ConfigPath); err != nil {
		return serviceConfig{}, err
	}
	if err := autostart.ValidatePaths(cfg.AgentPath, cfg.ConfigPath); err != nil {
		return serviceConfig{}, err
	}
	return cfg, nil
}

func buildAgentCommand(cfg serviceConfig) (string, error) {
	return autostart.BuildCommand(cfg.AgentPath, cfg.ConfigPath)
}
