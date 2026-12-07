package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Windemiatrix/photosync/internal/config"
)

// A reader copies the examples of the reference into a file: each must parse,
// and the first one, the complete example, must also pass Validate.
func TestDocExample(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"config.md", "config.en.md"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(filepath.Join("..", "..", "docs", name))
			if err != nil {
				t.Fatal(err)
			}
			blocks := strings.Split(string(data), "```yaml\n")[1:]
			if len(blocks) == 0 {
				t.Fatal("no yaml block: the first one is the complete example")
			}
			for i, block := range blocks {
				block, _, _ = strings.Cut(block, "```")
				cfg, err := config.Parse([]byte(block))
				if err == nil && i == 0 {
					err = cfg.Validate()
				}
				if err != nil {
					t.Errorf("yaml block %d: %v", i+1, err)
				}
			}
		})
	}
}
