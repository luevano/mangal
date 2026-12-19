package cmd

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/sanitize"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/cobra"
)

var notificationsArgs = struct {
	Unread                bool
	Categories, Audiences []string
	Limit                 int
	All, Yes              bool
}{}

func init() {
	rootCmd.AddCommand(notificationsCmd)
	f := notificationsCmd.Flags()
	f.BoolVarP(&notificationsArgs.Unread, "unread", "u", false, "Only the unread ones")
	f.StringSliceVarP(&notificationsArgs.Categories, "category", "c", nil, "Only these categories: "+strings.Join(storage.NotificationCategories, ", "))
	f.StringSliceVarP(&notificationsArgs.Audiences, "audience", "a", nil, "Only these audiences: "+strings.Join(storage.NotificationAudiences, ", "))
	f.IntVarP(&notificationsArgs.Limit, "limit", "l", 0, "At most this many (0: all)")
	notificationsCmd.AddCommand(notificationsReadCmd, notificationsUnreadCmd, notificationsClearCmd)
	notificationsReadCmd.Flags().BoolVar(&notificationsArgs.All, "all", false, "Every one")
	notificationsClearCmd.Flags().BoolVar(&notificationsArgs.All, "all", false, "Every one")
	notificationsClearCmd.Flags().BoolVarP(&notificationsArgs.Yes, "yes", "y", false, "Clear them all without asking")
}

var notificationsCmd = &cobra.Command{
	Use:   "notifications",
	Short: "List your notifications",
	Long: `List your notifications, newest first: the results of what you did (a change applied or
failed, a job you started) and the server's (a watch's new chapters, its own jobs), the
same the TUI (alt+l) and the web UI show. On a server connection, your user's there.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		for flag, valid := range map[string][]string{"category": storage.NotificationCategories, "audience": storage.NotificationAudiences} {
			values, _ := cmd.Flags().GetStringSlice(flag)
			for _, v := range values {
				if !slices.Contains(valid, v) {
					return fmt.Errorf("--%s %q: one of %s", flag, v, strings.Join(valid, ", "))
				}
			}
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		list, err := svc.Notifications.List(ctxOf(cmd), storage.NotificationsFilter{
			Unread: notificationsArgs.Unread, Categories: notificationsArgs.Categories, Audiences: notificationsArgs.Audiences})
		if err != nil {
			return err
		}
		if len(list) == 0 {
			cmd.Println(i18n.T("cli.notifications.none", nil))
			return nil
		}
		if n := notificationsArgs.Limit; n > 0 && len(list) > n {
			list = list[:n]
		}
		for _, n := range list {
			unread := " "
			if !n.Read {
				unread = "*"
			}
			to := ""
			if n.Audience != storage.AudienceYours {
				to = " (" + n.Audience + ")"
			}
			if about := n.About(); about != "" {
				to += " [" + about + "]"
			}
			cmd.Printf("%s %d  %s  %s %s%s  %s\n", unread, n.ID, display.Time(n.At).Format("2006-01-02 15:04"), n.Level, n.Category, to, sanitize.Text(n.Text))
		}
		return nil
	},
}

// notificationsPick are the ids given, or --all.
func notificationsPick(args []string) (core.NotificationsPick, error) {
	if notificationsArgs.All {
		if len(args) != 0 {
			return core.NotificationsPick{}, fmt.Errorf("ids or --all, not both")
		}
		return core.NotificationsPick{All: true}, nil
	}
	if len(args) == 0 {
		return core.NotificationsPick{}, fmt.Errorf("no notifications given: their ids (mangal notifications), or --all")
	}
	pick := core.NotificationsPick{}
	for _, a := range args {
		id, err := strconv.ParseInt(a, 10, 64)
		if err != nil {
			return pick, fmt.Errorf("invalid notification id %q", a)
		}
		pick.IDs = append(pick.IDs, id)
	}
	return pick, nil
}

// markNotifications marks the notifications given read or unread.
func markNotifications(read bool) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		pick, err := notificationsPick(args)
		if err != nil {
			return err
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		n, err := svc.Notifications.Mark(ctxOf(cmd), pick, read)
		if err != nil {
			return err
		}
		what := "read"
		if !read {
			what = "unread"
		}
		successf(cmd, "marked %s %s", stringutil.Quantify(n, "notification", "notifications"), what)
		return nil
	}
}

var notificationsReadCmd = &cobra.Command{
	Use:   "read (ids... | --all)",
	Short: "Mark notifications read",
	RunE:  markNotifications(true),
}

var notificationsUnreadCmd = &cobra.Command{
	Use:   "unread ids...",
	Short: "Mark notifications unread",
	Args:  cobra.MinimumNArgs(1),
	RunE:  markNotifications(false),
}

var notificationsClearCmd = &cobra.Command{
	Use:   "clear (ids... | --all)",
	Short: "Remove notifications",
	RunE: func(cmd *cobra.Command, args []string) error {
		pick, err := notificationsPick(args)
		if err != nil {
			return err
		}
		if pick.All && !notificationsArgs.Yes && !confirm(cmd, i18n.T("cli.notifications.remove_all_ask", nil)) {
			cmd.Println(i18n.T("cli.notifications.remove_no", nil))
			return nil
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		n, err := svc.Notifications.Clear(ctxOf(cmd), pick)
		if err != nil {
			return err
		}
		successf(cmd, "removed %s", stringutil.Quantify(n, "notification", "notifications"))
		return nil
	},
}
