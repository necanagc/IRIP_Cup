package gost

import (
	"backend-go/internal/domain"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// ParseProfileYAML decodes and validates a GOST YAML profile strictly (rejecting unknown keys).
func ParseProfileYAML(raw string) (*ProfileConfig, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("empty gost profile YAML")
	}
	dec := yaml.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.KnownFields(true)

	var cfg ProfileConfig
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse gost profile YAML: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// LoadProfilesFromDir reads, parses, and validates all *.yaml/*.yml GOST profile files
// from the given directory, returning domain.GostProfile entries ready for DB upsert
// alongside their pre-parsed configs.
func LoadProfilesFromDir(dir string) ([]domain.GostProfile, map[string]*ProfileConfig, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read gost profiles dir %q: %w", dir, err)
	}

	var fileNames []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".yaml" || ext == ".yml" {
			fileNames = append(fileNames, e.Name())
		}
	}
	sort.Strings(fileNames)
	if len(fileNames) == 0 {
		return nil, nil, fmt.Errorf("no YAML profiles found in %q", dir)
	}

	profiles := make([]domain.GostProfile, 0, len(fileNames))
	parsed := make(map[string]*ProfileConfig, len(fileNames))
	for _, name := range fileNames {
		fullPath := filepath.Join(dir, name)
		rawBytes, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, nil, fmt.Errorf("read gost profile %s: %w", fullPath, err)
		}
		raw := string(rawBytes)
		cfg, err := ParseProfileYAML(raw)
		if err != nil {
			return nil, nil, fmt.Errorf("load %s: %w", fullPath, err)
		}
		profiles = append(profiles, domain.GostProfile{
			Code:       cfg.Code,
			Name:       strings.TrimSpace(cfg.Name),
			Department: strings.TrimSpace(cfg.Department),
			YAMLRules:  raw,
		})
		parsed[cfg.Code] = cfg
	}

	return profiles, parsed, nil
}

// profileCache caches parsed *ProfileConfig instances keyed by profile code + YAML hash.
type profileCache struct {
	mu       sync.RWMutex
	byKey    map[string]*ProfileConfig
	fallback map[string]*ProfileConfig
}

func newProfileCache(preloaded map[string]*ProfileConfig) *profileCache {
	fb := make(map[string]*ProfileConfig, len(preloaded))
	for k, v := range preloaded {
		fb[k] = v
	}
	return &profileCache{
		byKey:    make(map[string]*ProfileConfig),
		fallback: fb,
	}
}

func (c *profileCache) get(profile domain.GostProfile) (*ProfileConfig, error) {
	raw := strings.TrimSpace(profile.YAMLRules)
	if raw == "" {
		c.mu.RLock()
		cfg := c.fallback[profile.Code]
		if cfg == nil {
			cfg = c.fallback[domain.DefaultGostProfileCode]
		}
		c.mu.RUnlock()
		if cfg != nil {
			return cfg, nil
		}
		return nil, fmt.Errorf("gost profile %q has empty yaml_rules and no fallback loaded", profile.Code)
	}

	sum := sha256.Sum256([]byte(raw))
	key := profile.Code + ":" + hex.EncodeToString(sum[:8])

	c.mu.RLock()
	if cfg, ok := c.byKey[key]; ok {
		c.mu.RUnlock()
		return cfg, nil
	}
	c.mu.RUnlock()

	cfg, err := ParseProfileYAML(raw)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.byKey[key] = cfg
	c.mu.Unlock()
	return cfg, nil
}

func (c *profileCache) defaultConfig() *ProfileConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if cfg := c.fallback[domain.DefaultGostProfileCode]; cfg != nil {
		return cfg
	}
	for _, cfg := range c.fallback {
		if cfg != nil {
			return cfg
		}
	}
	return &ProfileConfig{}
}
