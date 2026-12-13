package envfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSetsMissingKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("# comment\nexport GUPPET_TEST_ENV_A=\"from-file\"\nGUPPET_TEST_ENV_B=keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GUPPET_TEST_ENV_B", "already")
	t.Cleanup(func() { os.Unsetenv("GUPPET_TEST_ENV_A") })

	if err := Load(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("GUPPET_TEST_ENV_A"); got != "from-file" {
		t.Fatalf("A = %q", got)
	}
	if got := os.Getenv("GUPPET_TEST_ENV_B"); got != "already" {
		t.Fatalf("B = %q", got)
	}
}

func TestLoadMissingFile(t *testing.T) {
	if err := Load(filepath.Join(t.TempDir(), ".env")); err != nil {
		t.Fatal(err)
	}
}
