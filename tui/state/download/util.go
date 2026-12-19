package download

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/theme/icon"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/util"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// noteFor is how long a provider's note is shown.
const noteFor = 15 * time.Second

// viewActive is the job's place in the queue, or its progress.
func (s *state) viewActive() string {
	j := s.job
	var head string
	switch j.Status {
	case jobs.Queued:
		head = icon.Queued.Colored() + " " + i18n.T("tui.download.queued_behind", map[string]string{"behind": s.styles.accent.Render(j.Behind)}) +
			s.sep + i18n.N("tui.download.ahead", j.Ahead, map[string]string{"providers": strings.Join(j.Providers, ", ")})
	case jobs.Waiting:
		head = icon.Timer.Colored() + " " + util.Capitalize(j.Message)
	default:
		head = icon.Progress.Colored() + " " + i18n.T("tui.download.downloading", nil) + s.sep + fmt.Sprintf("%d/%d", min(j.Done+1, j.Total), j.Total)
	}
	progress := 0.0
	if j.Total != 0 {
		progress = min(1, (float64(j.Done)+j.Part)/float64(j.Total))
	}
	message := util.Capitalize(j.Message)
	if j.Status == jobs.Queued {
		message = i18n.T("tui.download.waiting", nil)
	}
	if j.Note != "" && time.Since(j.NoteAt) < noteFor {
		message += s.sep + j.Note
	}
	line := s.spinner.View() + " " + style.Normal.Secondary.Render(message)
	if s.size.Width > 1 {
		// one line each, or the viewport below would be pushed off
		line = ansi.Truncate(line, s.size.Width-1, "…")
		head = ansi.Truncate(head, s.size.Width-1, "…")
	}
	return lipgloss.JoinVertical(
		lipgloss.Left,
		head,
		" ",
		s.progress.ViewAs(progress),
		" ",
		line,
	)
}

// getEach are the results to download, downloaded and failed.
func getEach(results []core.JobResult) (d, s, f []core.JobResult) {
	for _, r := range results {
		switch {
		case r.ToDownload():
			d = append(d, r)
		case r.Succeed():
			s = append(s, r)
		case r.Failed():
			f = append(f, r)
		}
	}
	return d, s, f
}

func (s *state) viewDownloaded() string {
	down, succ, fail := getEach(s.job.Results)
	var lines []string
	switch {
	case s.gone:
		lines = append(lines, s.styles.warning.Render(i18n.T("tui.download.gone", nil)))
	case s.job.Status == jobs.Cancelled:
		lines = append(lines, s.styles.warning.Render(i18n.T("tui.download.cancelled", nil)))
	case s.job.Error != "":
		lines = append(lines, s.styles.failed.Render(util.Capitalize(s.job.Error)))
	case s.job.Status == jobs.Done:
		lines = append(lines, s.styles.succeed.Render(util.Capitalize(s.job.Message)))
	}
	if len(down) != 0 {
		lines = append(lines, s.viewChapterList(i18n.T("tui.download.to_download", nil), s.styles.toDownload, down))
	}
	if len(succ) != 0 {
		lines = append(lines, s.viewChapterList(i18n.T("tui.download.succeeded", nil), s.styles.succeed, succ))
	}
	if len(fail) != 0 {
		lines = append(lines, s.viewChapterList(i18n.T("tui.download.failed", nil), s.styles.failed, fail))
	}
	unavailable := slices.DeleteFunc(slices.Clone(s.job.Results), func(r core.JobResult) bool { return r.Unavailable == "" })
	if len(unavailable) != 0 {
		lines = append(lines, s.viewChapterList(i18n.T("tui.download.unavailable", nil), s.styles.warning, unavailable))
	}
	expl := "\n" + i18n.T("tui.download.template", nil)
	lines = append(lines, s.styles.toDownload.Render(expl))
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (s *state) viewChapterList(header string, headerStyle lipgloss.Style, chaps []core.JobResult) string {
	var sb strings.Builder
	sb.Grow(200)

	sb.WriteString(headerStyle.Render(header))
	sb.WriteByte('\n')

	item := s.styles.itemEnum.Foreground(headerStyle.GetForeground()).Render(icon.Item.Raw())
	subItm := s.styles.subItemEnum.Foreground(headerStyle.GetForeground()).Render(icon.SubItem.Raw())
	var lastDir string
	for i, ch := range chaps {
		if dir := filepath.Dir(ch.Path); ch.Path != "" && dir != lastDir {
			lastDir = dir
			sb.WriteString(item)
			sb.WriteString(s.styles.toDownload.Render(lastDir))
			sb.WriteByte('\n')
		}
		sb.WriteString(subItm)
		sb.WriteString(renderChapter(ch, style.Normal.Base, s.styles.toDownload, s.styles.succeed, s.styles.failed, s.styles.warning))
		if i < len(chaps)-1 {
			sb.WriteByte('\n')
		}
	}

	return sb.String()
}

// renderChapter is the chapter with its download status and file.
func renderChapter(c core.JobResult, normal, toDownload, succeed, failed, warning lipgloss.Style) string {
	str := stringutil.FormatFloat32(c.Chapter) + " - " + c.Title
	if c.Unavailable != "" {
		return toDownload.Render(str + " - " + c.Unavailable)
	}
	if c.Failed() {
		return toDownload.Render(str+" - ") + failed.Render(c.Error)
	}
	if c.Path == "" {
		return toDownload.Render(str)
	}

	s := toDownload
	status := i18n.T("tui.download.status", map[string]string{"status": c.Status})
	switch metadata.DownloadStatus(c.Status) {
	case metadata.DownloadStatusNew:
		s = normal
		status = succeed.Render(status)
	case metadata.DownloadStatusMissingMetadata, metadata.DownloadStatusOverwritten, metadata.DownloadStatusSkip:
		status = warning.Render(status)
	case metadata.DownloadStatusFailed:
		status = failed.Render(status)
	default: // exists or other
		status = toDownload.Render(status)
	}
	if c.Skipped != "" {
		status = warning.Render(i18n.T("tui.download.skipped", map[string]string{"reason": c.Skipped}))
	}
	return s.Render(str+" - ") + status + s.Render(" - "+i18n.T("tui.download.file", map[string]string{"file": filepath.Base(c.Path)}))
}
