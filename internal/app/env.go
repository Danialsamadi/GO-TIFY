package app

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/joho/godotenv"
)

// UpdateEnv updates the .env file with the provided map of key-values
func UpdateEnv(updates map[string]string) error {
	// Load existing env to preserve other keys
	env, err := godotenv.Read()
	if err != nil {
		// If file doesn't exist, start empty
		env = make(map[string]string)
	}

	// Update values
	for k, v := range updates {
		env[k] = v
		// Also update current process env so changes take effect immediately
		os.Setenv(k, v)
	}

	// Write back to .env
	return godotenv.Write(env, ".env")
}

// WriteEnv manual implementation if godotenv.Write is not available or behaves unexpectedly
// (godotenv.Write is available in v1.4.0+, assuming we have it)
func WriteEnvManual(env map[string]string, filename string) error {
	var lines []string
	for k, v := range env {
		lines = append(lines, fmt.Sprintf("%s=\"%s\"", k, v))
	}
	sort.Strings(lines) // Sort for determinism
	
	content := strings.Join(lines, "\n")
	return os.WriteFile(filename, []byte(content), 0644)
}

