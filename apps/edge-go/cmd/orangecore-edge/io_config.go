package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func loadIORuntimeConfig() (ioControllerConfig, error) {
	enabledText := envOrDefault("ORANGECORE_IO_ENABLED", "false")
	enabled, err := strconv.ParseBool(enabledText)
	if err != nil {
		return ioControllerConfig{}, fmt.Errorf("ORANGECORE_IO_ENABLED must be a boolean: %w", err)
	}
	allowed, err := parseOutputAllowlist(envOrDefault("ORANGECORE_IO_OUTPUTS", "1000-1015"))
	if err != nil {
		return ioControllerConfig{}, fmt.Errorf("ORANGECORE_IO_OUTPUTS: %w", err)
	}
	expectedModule := envOrDefault("ORANGECORE_IO_EXPECTED_MODULE", expectedModuleName)
	if expectedModule != expectedModuleName {
		return ioControllerConfig{}, fmt.Errorf("ORANGECORE_IO_EXPECTED_MODULE must be N2161 for this ABI")
	}
	keyPath := envOrDefault("ORANGECORE_IO_FTOK_PATH", defaultFtokPath)
	if !filepath.IsAbs(keyPath) || filepath.Clean(keyPath) != keyPath {
		return ioControllerConfig{}, fmt.Errorf("ORANGECORE_IO_FTOK_PATH must be a clean absolute path")
	}
	projectIDValue, err := strconv.Atoi(envOrDefault("ORANGECORE_IO_FTOK_PROJECT_ID", strconv.Itoa(defaultFtokProjectID)))
	if err != nil || projectIDValue < 1 || projectIDValue > 255 {
		return ioControllerConfig{}, fmt.Errorf("ORANGECORE_IO_FTOK_PROJECT_ID must be an integer between 1 and 255")
	}
	return ioControllerConfig{
		Enabled:          enabled,
		AllowedAddresses: allowed,
		ExpectedModule:   expectedModule,
		KeyPath:          keyPath,
		ProjectID:        uint8(projectIDValue),
		MinInterval:      250 * time.Millisecond,
		MaxInterval:      2 * time.Second,
		MaxCycles:        20,
	}, nil
}

func parseOutputAllowlist(value string) (map[int]bool, error) {
	allowed := make(map[int]bool)
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			return nil, fmt.Errorf("empty output entry")
		}
		start, end, err := parseAddressItem(item)
		if err != nil {
			return nil, err
		}
		if start < firstOutputAddress || end >= firstOutputAddress+outputCount || start > end {
			return nil, fmt.Errorf("address range %q must stay within 1000-1015", item)
		}
		for address := start; address <= end; address++ {
			allowed[address] = true
		}
	}
	if len(allowed) == 0 {
		return nil, fmt.Errorf("at least one output must be allowed")
	}
	return allowed, nil
}

func parseAddressItem(item string) (int, int, error) {
	if strings.Count(item, "-") > 1 {
		return 0, 0, fmt.Errorf("invalid address entry %q", item)
	}
	parts := strings.SplitN(item, "-", 2)
	start, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, fmt.Errorf("invalid address %q", item)
	}
	end := start
	if len(parts) == 2 {
		end, err = strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil {
			return 0, 0, fmt.Errorf("invalid address range %q", item)
		}
	}
	return start, end, nil
}
