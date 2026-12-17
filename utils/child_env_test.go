package utils

import (
	"os/exec"
	"testing"
)

func TestChildEnvDropsSecrets(t *testing.T) {
	t.Setenv("MESSAGE_BROKER_URL", "amqp://u:p@rabbit")

	env := ChildEnv()
	if env == nil {
		t.Fatal("ChildEnv() is nil, the child would inherit the environment")
	}

	cmd := exec.Command("env")
	cmd.Env = env

	out, err := cmd.Output()
	if err != nil {
		t.Skip("env is not available:", err)
	}

	if len(out) != 0 {
		t.Errorf("child environment = %q, want empty", out)
	}
}
