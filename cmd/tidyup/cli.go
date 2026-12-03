package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

const longHelp = `tidyup — pembersih cache developer yang aman untuk macOS

Konfigurasi: ~/.config/tidy/config.toml`

const usageTemplate = `Pemakaian:{{if .HasAvailableSubCommands}}
  {{.CommandPath}} <perintah> [flag]{{else}}
  {{.UseLine}}{{end}}{{if .HasExample}}

Contoh:
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}

Perintah:{{range .Commands}}{{if .IsAvailableCommand}}
  {{rpad .Name .NamePadding}} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

Flag:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableSubCommands}}

Pakai "{{.CommandPath}} <perintah> --help" untuk detail.{{end}}
`

// exitError carries a process exit code through cobra.
type exitError int

func (e exitError) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

func exitWith(code int) error {
	if code == 0 {
		return nil
	}
	return exitError(code)
}

func (a *app) run(ctx context.Context, args []string) int {
	root := a.rootCmd()
	root.SetArgs(args)
	root.SetOut(a.stdout)
	root.SetErr(a.stderr)
	root.SetIn(a.stdin)

	err := root.ExecuteContext(ctx)
	var code exitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &code):
		return int(code)
	default:
		a.errorf("%v", err)
		return 2
	}
}

func (a *app) rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "tidyup",
		Long:          longHelp,
		Version:       buildVersion(),
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				a.errorf("perintah %q tidak dikenal\n", args[0])
			}
			fmt.Fprint(a.stderr, cmd.UsageString())
			return exitError(2)
		},
	}
	root.SetVersionTemplate("tidyup {{.Version}}\n")
	root.SetUsageTemplate(usageTemplate)
	root.CompletionOptions.HiddenDefaultCmd = true
	root.AddCommand(a.scanCmd(), a.cleanCmd(), a.bigCmd(), a.versionCmd())

	root.InitDefaultVersionFlag()
	root.Flags().Lookup("version").Usage = "tampilkan versi"
	for _, c := range append(root.Commands(), root) {
		c.InitDefaultHelpFlag()
		c.Flags().Lookup("help").Usage = "tampilkan bantuan"
		c.DisableFlagsInUseLine = true
	}
	return root
}

func (a *app) scanCmd() *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "scan [--json]",
		Short: "Tampilkan ukuran lokasi cache yang dikenal",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return exitWith(a.scan(cmd.Context(), args, jsonOut))
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	return cmd
}

func (a *app) cleanCmd() *cobra.Command {
	var opt cleanOpts
	cmd := &cobra.Command{
		Use:   "clean [nama...] [--yes] [--all] [-i]",
		Short: "Bersihkan cache (default: dry-run)",
		Example: `  tidyup clean xcode-derived         # tampilkan rencana
  tidyup clean xcode-derived --yes   # bersihkan
  tidyup clean --all                 # semua cache yang aman dihapus
  tidyup clean -i                    # pilih lewat daftar interaktif`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return exitWith(a.clean(cmd.Context(), args, opt))
		},
	}
	cmd.Flags().BoolVarP(&opt.yes, "yes", "y", false, "bersihkan tanpa konfirmasi")
	cmd.Flags().BoolVar(&opt.all, "all", false, "pilih semua target yang aman dihapus")
	cmd.Flags().BoolVarP(&opt.interactive, "interactive", "i", false, "pilih target lewat daftar interaktif")
	return cmd
}

func (a *app) bigCmd() *cobra.Command {
	var n int
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "big [path] [-n N] [--json]",
		Short: "Tampilkan isi terbesar sebuah folder (default ~/Downloads)",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return exitWith(a.big(cmd.Context(), args, n, jsonOut))
		},
	}
	cmd.Flags().IntVarP(&n, "limit", "n", 20, "jumlah entri yang ditampilkan")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON")
	return cmd
}

func (a *app) versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Tampilkan versi",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintf(a.stdout, "tidyup %s\n", buildVersion())
		},
	}
}
