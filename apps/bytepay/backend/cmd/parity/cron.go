package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

var (
	cronLaravelDir string
	cronGoBinary   string
	cronLaravelEnv []string
)

func withEnv(base []string, overrides ...string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		key, _, _ := strings.Cut(kv, "=")
		replaced := false
		for _, o := range overrides {
			if k, _, _ := strings.Cut(o, "="); strings.EqualFold(k, key) {
				replaced = true
			}
		}
		if !replaced {
			out = append(out, kv)
		}
	}
	return append(out, overrides...)
}

func runCron() error {
	if cronLaravelDir == "" || cronGoBinary == "" {
		return errors.New("CRON needs -cron-laravel and -cron-go")
	}
	laravel := exec.Command("php", "artisan", "app:cron-job")
	laravel.Dir = cronLaravelDir
	laravel.Env = withEnv(os.Environ(), cronLaravelEnv...)
	if out, err := laravel.CombinedOutput(); err != nil {
		return fmt.Errorf("laravel cron: %v: %s", err, strings.TrimSpace(string(out)))
	}
	goCron := exec.Command(cronGoBinary, "-env", "none", "-cron")
	goCron.Env = os.Environ()
	if out, err := goCron.CombinedOutput(); err != nil {
		return fmt.Errorf("go cron: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
