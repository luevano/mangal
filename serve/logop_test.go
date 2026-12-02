package serve

import (
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
)

func TestLogOp(t *testing.T) {
	log.Init(log.Options{Level: log.LevelInfo})
	logOp(opEvent{"done", storage.Op{ID: 7, Kind: "upgrade", Summary: "upgrade 327 chapters", Steps: 0, Origin: "mangal library upgrade"}})
	logOp(opEvent{"started", storage.Op{ID: 8, Kind: "merge", Summary: "merge 3 into 4", Origin: "api: user david"}})
	lines := log.Lines()
	if !strings.Contains(lines, "operation 7 (upgrade, by mangal library upgrade) done: upgrade 327 chapters (0 file changes)") {
		t.Errorf("the CLI's operation isn't logged: %q", lines)
	}
	if strings.Contains(lines, "operation 8") {
		t.Errorf("the API's operation is logged twice: %q", lines)
	}
}
