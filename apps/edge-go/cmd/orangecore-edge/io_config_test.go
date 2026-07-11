package main

import "testing"

func TestLoadIORuntimeConfigDefaultsDisabled(t *testing.T) {
	t.Setenv("ORANGECORE_IO_ENABLED", "")
	t.Setenv("ORANGECORE_IO_OUTPUTS", "")
	config, err := loadIORuntimeConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.Enabled || len(config.AllowedAddresses) != 16 {
		t.Fatalf("unexpected defaults: %+v", config)
	}
	if config.ExpectedModule != "N2161" {
		t.Fatalf("expected module=%q", config.ExpectedModule)
	}
	if config.KeyPath != "/usr" || config.ProjectID != 1 {
		t.Fatalf("unexpected ftok config: path=%q project=%d", config.KeyPath, config.ProjectID)
	}
}

func TestLoadIORuntimeConfigValidatesExpectedModule(t *testing.T) {
	for _, module := range []string{"N2162", "N2161;rm"} {
		t.Run(module, func(t *testing.T) {
			t.Setenv("ORANGECORE_IO_EXPECTED_MODULE", module)
			if _, err := loadIORuntimeConfig(); err == nil {
				t.Fatal("expected unsupported module name")
			}
		})
	}
}

func TestLoadIORuntimeConfigValidatesFtokConfig(t *testing.T) {
	t.Run("path", func(t *testing.T) {
		t.Setenv("ORANGECORE_IO_FTOK_PATH", "relative/path")
		if _, err := loadIORuntimeConfig(); err == nil {
			t.Fatal("expected invalid ftok path")
		}
	})
	t.Run("project id", func(t *testing.T) {
		t.Setenv("ORANGECORE_IO_FTOK_PROJECT_ID", "256")
		if _, err := loadIORuntimeConfig(); err == nil {
			t.Fatal("expected invalid ftok project id")
		}
	})
}

func TestLoadIORuntimeConfigParsesStrictAllowlist(t *testing.T) {
	t.Setenv("ORANGECORE_IO_ENABLED", "true")
	t.Setenv("ORANGECORE_IO_OUTPUTS", "1000-1002, 1007, 1015")
	config, err := loadIORuntimeConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !config.Enabled || len(config.AllowedAddresses) != 5 || !config.AllowedAddresses[1007] {
		t.Fatalf("unexpected config: %+v", config)
	}
}

func TestLoadIORuntimeConfigRejectsUnsafeValues(t *testing.T) {
	values := []string{"999-1001", "1000.1", "1000-1016", "1000,garbage", "1010-1000"}
	for _, value := range values {
		t.Run(value, func(t *testing.T) {
			t.Setenv("ORANGECORE_IO_OUTPUTS", value)
			if _, err := loadIORuntimeConfig(); err == nil {
				t.Fatal("expected invalid allowlist")
			}
		})
	}
}
