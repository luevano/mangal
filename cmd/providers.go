package cmd

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/remote"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/provider/info"
	"github.com/luevano/mangal/v5/provider/install"
	"github.com/luevano/mangal/v5/provider/manager"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(providersCmd)
}

var providersCmd = &cobra.Command{
	Use:   "providers",
	Short: "Providers management",
	Args:  cobra.NoArgs,
}

func init() {
	providersCmd.AddCommand(providersAddCmd)
}

var providersAddCmd = &cobra.Command{
	Use:   "add <url>",
	Short: "Install provider",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := path.Ensure(path.Providers())
		if err != nil {
			return err
		}
		providerInfo, err := install.Add(cmd.Context(), dir, args[0], cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.providers.installed", map[string]string{"name": providerInfo.Name, "provider": providerInfo.ID}))
		return nil
	},
}

func init() {
	providersCmd.AddCommand(providersUpCmd)
}

var providersUpCmd = &cobra.Command{
	Use:   "up",
	Short: "Update providers",
	Long: `Update the installed providers: a git pull of each. On a server (--remote, connection) the
server's, with an admin's token.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		rc, err := connectRemote(cmd)
		if err != nil {
			return err
		}
		if rc != nil {
			sayOn(cmd, rc)
			return updateRemoteProviders(cmd, rc)
		}
		dir, err := path.Ensure(path.Providers())
		if err != nil {
			return err
		}
		return install.Update(cmd.Context(), dir, cmd.ErrOrStderr())
	},
}

// updateRemoteProviders updates the server's providers, says what each did.
func updateRemoteProviders(cmd *cobra.Command, rc *remote.Client) error {
	res, err := rc.UpdateProviders(ctxOf(cmd))
	if err != nil {
		return err
	}
	var errs []error
	for _, p := range res.Providers {
		cmd.Printf("%s: %s\n", p.Dir, p.Status)
		if p.Error != nil {
			errs = append(errs, fmt.Errorf("update %s: %s", p.Dir, *p.Error))
		}
	}
	if res.Problems != nil {
		for _, problem := range *res.Problems {
			cmd.PrintErrln(i18n.T("cli.warning", map[string]string{"text": problem}))
		}
	}
	return errors.Join(errs...)
}

func init() {
	providersCmd.AddCommand(providersLsCmd)
	providersLsCmd.Flags().BoolP("mirrors", "m", false, "Also list each provider's website and mirrors (for providers.mirrors)")
}

var providersLsCmd = &cobra.Command{
	Use:   "ls",
	Short: "List installed providers",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		rc, err := connectRemote(cmd)
		if err != nil {
			return err
		}
		var loaders []libmangal.ProviderLoader
		if rc != nil {
			sayOn(cmd, rc)
			if loaders, err = rc.Loaders(ctxOf(cmd)); err != nil {
				return err
			}
		} else {
			var problems []error
			if loaders, problems, err = manager.Load(); err != nil {
				return err
			}
			for _, p := range problems {
				cmd.PrintErrln(i18n.T("cli.warning", map[string]string{"text": i18n.T("cli.providers.skipped", map[string]string{"error": p.Error()})}))
			}
		}

		withMirrors, _ := cmd.Flags().GetBool("mirrors")
		for _, loader := range loaders {
			info := loader.Info()
			if info.Traits.Hidden {
				continue
			}
			disabled := config.ProviderDisabled(info.ID)
			if l, ok := loader.(remote.Loader); ok {
				disabled = l.Disabled()
			}
			if disabled {
				cmd.Println(i18n.T("cli.providers.disabled", map[string]string{"provider": info.ID}))
			} else {
				cmd.Println(info.ID)
			}
			if withMirrors && len(info.Mirrors) != 0 {
				preferred := config.Providers.Mirrors.Get()[info.ID]
				if l, ok := loader.(remote.Loader); ok {
					preferred = l.Preferred()
				}
				for _, site := range append([]string{info.Website}, info.Mirrors...) {
					mark := ""
					if site == preferred || (preferred == "" && site == info.Website) {
						mark = " " + i18n.T("cli.providers.preferred", nil)
					}
					cmd.Printf("  %s%s\n", site, mark)
				}
			}
		}

		return nil
	},
}

func init() {
	providersCmd.AddCommand(providersDisableCmd, providersEnableCmd)
}

var providersDisableCmd = &cobra.Command{
	Use:   "disable <id>",
	Short: "Disable a provider (providers.disabled)",
	Long: `Disable a provider: it isn't offered for searching or browsing, watch checks and jobs
skip it. Its library mangas, downloads, watches and settings stay. On a server (--remote,
connection) the server's, with an admin's token.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error { return setProviderDisabled(cmd, args[0], true) },
}

var providersEnableCmd = &cobra.Command{
	Use:   "enable <id>",
	Short: "Enable a disabled provider",
	Long:  `Enable a provider disabled with mangal providers disable. An id that isn't installed is dropped from providers.disabled.`,
	Args:  cobra.ExactArgs(1),
	RunE:  func(cmd *cobra.Command, args []string) error { return setProviderDisabled(cmd, args[0], false) },
}

func setProviderDisabled(cmd *cobra.Command, id string, disabled bool) error {
	svc, err := newServices(cmd)
	if err != nil {
		return err
	}
	if err := svc.Providers.SetDisabled(ctxOf(cmd), id, disabled); err != nil {
		return err
	}
	if disabled {
		successf(cmd, "%s", i18n.T("cli.providers.disabled_now", map[string]string{"provider": id}))
	} else {
		successf(cmd, "%s", i18n.T("cli.providers.enabled_now", map[string]string{"provider": id}))
	}
	return nil
}

var providersRmArgs = struct {
	Force, Yes bool
}{}

func init() {
	providersCmd.AddCommand(providersRmCmd)
	f := providersRmCmd.Flags()
	f.BoolVar(&providersRmArgs.Force, "force", false, "Remove it even with local work (not a git repository, no remote, uncommitted or unpushed changes)")
	f.BoolVarP(&providersRmArgs.Yes, "yes", "y", false, "Don't ask")
}

var providersRmCmd = &cobra.Command{
	Use:   "rm <dir>...",
	Short: "Remove installed providers by their directory name",
	Long: `Remove installed providers by their directory name, for good. One with local work (not
a git repository, no remote, uncommitted changes or commits on no remote branch) is refused
unless --force. It asks first (--yes doesn't; without a terminal it's needed).`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := path.Providers()
		for _, tag := range args {
			work, err := install.LocalWork(dir, tag)
			if err != nil {
				return err
			}
			question := i18n.T("cli.providers.remove_ask", map[string]string{"provider": strconv.Quote(tag)})
			if work != "" {
				if !providersRmArgs.Force {
					return fmt.Errorf("provider %q has local work (%s): --force removes it anyway", tag, work)
				}
				question = i18n.T("cli.providers.remove_work_ask", map[string]string{"provider": strconv.Quote(tag), "work": work})
			}
			if !providersRmArgs.Yes && !confirm(cmd, question) {
				cmd.Println(i18n.T("cli.providers.remove_no", map[string]string{"provider": tag}))
				continue
			}
			if err := install.Remove(dir, tag); err != nil {
				return err
			}
			successf(cmd, "%s", i18n.T("cli.providers.removed", map[string]string{"provider": tag}))
		}
		return nil
	},
}

func init() {
	providersCmd.AddCommand(providersNewCmd)

	f := providersNewCmd.Flags()
	f.StringP("directory", "d", "", "Directory in which new providers will be created")
	configKeyFlag(f, "directory", config.Providers.Path.Key)
	f.StringVar(&providersNewArgs.ID, "id", "", "Provider id, also the name of its directory")
	f.StringVar(&providersNewArgs.Name, "name", "", "Provider name (default: the id)")
	f.StringVar(&providersNewArgs.Website, "website", "", "Website the provider scrapes, e.g. https://example.com")
	f.StringVar(&providersNewArgs.Description, "description", "", "Provider description")

	providersNewCmd.MarkFlagDirname("directory")
	providersNewCmd.MarkFlagRequired("id")
}

var providersNewArgs libmangal.ProviderInfo

var providersNewCmd = &cobra.Command{
	Use:   "new",
	Short: "Create a new Lua provider from the template",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		dir, err := path.Ensure(path.Providers())
		if err != nil {
			return err
		}
		providerInfo := providersNewArgs
		if providerInfo.Name == "" {
			providerInfo.Name = providerInfo.ID
		}
		providerInfo.Version = "0.1.0"
		if err := install.New(dir, info.Info{ProviderInfo: providerInfo, Type: info.TypeLua}); err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.providers.created", map[string]string{"path": filepath.Join(dir, providerInfo.ID)}))
		return nil
	},
}
