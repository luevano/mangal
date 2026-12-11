package cmd

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// history clear is an operation: the undo brings the reads back
func TestHistoryClearUndo(t *testing.T) {
	historySt, err := cache.Storage()
	if err != nil {
		t.Fatal(err)
	}
	historyUser, err := cache.LocalUserOf(historySt)
	history := historySt.History().Of(historyUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Record(storage.Read{Provider: "p", MangaID: "m", MangaTitle: "M", Chapter: 1, Last: time.Now()}); err != nil {
		t.Fatal(err)
	}
	historyClearArgs.Yes = true
	t.Cleanup(func() { historyClearArgs.Yes = false })
	historyClearCmd.SetOut(io.Discard)
	historyClearCmd.SetErr(io.Discard)
	if err := historyClearCmd.RunE(historyClearCmd, []string{"p"}); err != nil {
		t.Fatal(err)
	}
	if reads, _ := history.List("p", ""); len(reads) != 0 {
		t.Fatalf("not cleared: %+v", reads)
	}

	c, err := newCore()
	if err != nil {
		t.Fatal(err)
	}
	plan, err := c.Changes.Plan(context.Background(), core.UndoReq{})
	if err != nil || plan.Detail.(library.UndoPlan).Op.Kind != "history-clear" {
		t.Fatalf("plan %+v, %v", plan, err)
	}
	if _, err := c.Changes.ApplyPlan(context.Background(), plan, core.ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if reads, _ := history.List("p", ""); len(reads) != 1 {
		t.Errorf("not back: %+v", reads)
	}
}

func TestHistoryMark(t *testing.T) {
	libSt, err := cache.Storage()
	lib := libSt.Library()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for _, n := range []float32{1, 2, 3} {
		if err := lib.RecordDownload(root, "Mark", storage.Download{Path: fmt.Sprintf("%s/Mark/%g.cbz", root, n), Provider: "p", MangaID: "mark", MangaTitle: "Mark", Chapter: n, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	m, _, _ := lib.MangaBySource("p", "mark")
	// the other tests' scans would find its folder missing
	t.Cleanup(func() { _ = lib.RemoveManga(m.ID) })
	id := strconv.FormatInt(m.ID, 10)
	t.Cleanup(func() { historyMarkArgs.Chapters, historyMarkArgs.Unread = "", false })
	run := func(chapters string, unread bool, args ...string) (string, error) {
		historyMarkArgs.Chapters, historyMarkArgs.Unread = chapters, unread
		return runCmd(t, historyMarkCmd, func() error { return historyMarkCmd.RunE(historyMarkCmd, args) })
	}
	historySt, err := cache.Storage()
	if err != nil {
		t.Fatal(err)
	}
	historyUser, err := cache.LocalUserOf(historySt)
	history := historySt.History().Of(historyUser)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := run("-2", false, id); err != nil || !strings.Contains(out, "marked 2 chapters read (of 2 selected)") {
		t.Fatalf("mark read: %v\n%s", err, out)
	}
	if reads, _ := history.List("p", "mark"); len(reads) != 2 {
		t.Errorf("reads %+v", reads)
	}
	if out, err := run("1,3", true, id); err != nil || !strings.Contains(out, "marked 1 chapter unread (of 2 selected)") {
		t.Fatalf("mark unread: %v\n%s", err, out)
	}
	if reads, _ := history.List("p", "mark"); len(reads) != 1 || reads[0].Chapter != 2 {
		t.Errorf("reads %+v", reads)
	}
	if _, err := run("1", false); err == nil {
		t.Error("no manga, no error")
	}
}
