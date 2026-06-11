package deploy

import (
	"fmt"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

type DeployConfig struct {
	Deploy struct {
		Name string `toml:"name"`
		Env  string `toml:"env"`
	} `toml:"deploy"`
	Resources struct {
		CPU    int `toml:"cpu"`
		Memory int `toml:"memory"`
	} `toml:"resources"`
	Build struct {
		Command    string `toml:"command"`
		Entrypoint string `toml:"entrypoint"`
	} `toml:"build"`
	Ports []struct {
		Port     int    `toml:"port"`
		Protocol string `toml:"protocol"`
	} `toml:"ports"`
}

func DefaultConfig(dir string) *DeployConfig {
	cfg := &DeployConfig{}
	cfg.Deploy.Name = filepath.Base(dir)
	cfg.Deploy.Env = "production"
	cfg.Resources.CPU = 2
	cfg.Resources.Memory = 2048
	cfg.Ports = append(cfg.Ports, struct {
		Port     int    `toml:"port"`
		Protocol string `toml:"protocol"`
	}{Port: 8080, Protocol: "tcp"})
	return cfg
}

func ConfigFilePath(root string) string {
	p := filepath.Join(root, "orcl.toml")
	return p
}

func LoadConfig(path string) (*DeployConfig, error) {
	var cfg DeployConfig
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &cfg, nil
}

func MergeFlags(cfg *DeployConfig, name, env string, memory int) {
	if name != "" {
		cfg.Deploy.Name = name
	}
	if env != "" {
		cfg.Deploy.Env = env
	}
	if memory > 0 {
		cfg.Resources.Memory = memory
	}
}

func DisplayConfig(cfg *DeployConfig) string {
	s := "-- Deployment Configuration --\n"
	s += fmt.Sprintf("  Name:        %s\n", cfg.Deploy.Name)
	s += fmt.Sprintf("  Environment: %s\n", cfg.Deploy.Env)
	s += "  Resources:\n"
	s += fmt.Sprintf("    CPU:    %d vCPUs\n", cfg.Resources.CPU)
	s += fmt.Sprintf("    Memory: %d MB\n", cfg.Resources.Memory)
	s += "  Build:\n"
	s += fmt.Sprintf("    Command:    %s\n", orDefault(cfg.Build.Command, "(none)"))
	s += fmt.Sprintf("    Entrypoint: %s\n", orDefault(cfg.Build.Entrypoint, "(none)"))
	s += "  Ports:\n"
	if len(cfg.Ports) == 0 {
		s += "    (none)\n"
	}
	for _, p := range cfg.Ports {
		s += fmt.Sprintf("    - %d/%s\n", p.Port, p.Protocol)
	}
	s += "-------------------------------\n"
	return s
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func ConfirmDeploy(display string) (bool, error) {
	fmt.Print(display)
	fmt.Print("Continue with this configuration? [Y/n]: ")

	var resp string
	if _, err := fmt.Scanln(&resp); err != nil {
		// EOF or empty means yes
		return true, nil
	}

	switch resp {
	case "y", "Y", "yes", "YES", "":
		return true, nil
	default:
		return false, nil
	}
}
