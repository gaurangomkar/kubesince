package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/gaurangomkar/kubesince/deploy"
	"github.com/gaurangomkar/kubesince/internal/config"
	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/source/builtin"
)

// Execute runs the CLI and returns the process status.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	root := newRoot(stdout, stderr)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.ExecuteContext(ctx); err != nil {
		var ee *exitError
		if errors.As(err, &ee) {
			if ee.Msg != "" {
				_, _ = fmt.Fprintln(stderr, ee.Msg)
			}
			return ee.Code
		}
		_, _ = fmt.Fprintln(stderr, err.Error())
		return 1
	}
	return 0
}

type flagSet struct {
	namespace  string
	context    string
	at         string
	window     time.Duration
	after      time.Duration
	sources    []string
	minScore   float64
	top        int
	output     string
	explain    bool
	showValues bool
	githubRepo string
	configPath string
	noColor    bool
}

func newRoot(stdout, stderr io.Writer) *cobra.Command {
	f := &flagSet{}
	root := &cobra.Command{
		Use:   "kubesince <target>",
		Short: "Timeline of what changed around a workload",
		Long: `kubesince rebuilds the timeline of what changed around a Kubernetes workload
before an incident, from the cluster itself. It only calls get and list.

Examples:
  kubesince deploy/checkout -n shop --at 40m
  kubesince sts/db --at 2026-12-05T02:14:00Z --explain
  kubesince sources
  kubesince rbac`,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTimeline(cmd.Context(), cmd, f, args, stdout, stderr)
		},
	}
	root.Flags().StringVarP(&f.namespace, "namespace", "n", "", "namespace (default from kubeconfig context)")
	root.Flags().StringVar(&f.context, "context", "", "kubeconfig context")
	root.Flags().StringVar(&f.at, "at", "", `incident start: RFC3339, "14:05" (today, local), or a duration ago like "40m" (default now)`)
	root.Flags().DurationVar(&f.window, "window", model.DefaultWindow, "how far before --at to look")
	root.Flags().DurationVar(&f.after, "after", model.DefaultAfter, "how far after --at to keep showing events")
	root.Flags().StringSliceVar(&f.sources, "sources", nil, "limit sources (default: all that are available)")
	root.Flags().Float64Var(&f.minScore, "min-score", model.DefaultMinScore, "hide lines under this score")
	root.Flags().IntVar(&f.top, "top", model.DefaultTop, "show the top N suspects above the timeline")
	root.Flags().StringVarP(&f.output, "output", "o", "table", "output format: table, timeline, markdown or json")
	root.Flags().BoolVar(&f.explain, "explain", false, "print the score breakdown for each line")
	root.Flags().BoolVar(&f.showValues, "show-values", false, "show truncated values for non-Secret objects")
	root.Flags().StringVar(&f.githubRepo, "github-repo", "", "owner/name for the GitHub source")
	root.Flags().StringVar(&f.configPath, "config", "", "path to .kubesince.yaml")
	root.Flags().BoolVar(&f.noColor, "no-color", false, "disable color")

	root.AddCommand(newSources(f, stdout, stderr))
	root.AddCommand(newRBAC(stdout))
	root.AddCommand(newVersion(stdout))
	root.AddCommand(newCompletion(stdout))
	return root
}

func runTimeline(ctx context.Context, cmd *cobra.Command, f *flagSet, args []string, stdout, stderr io.Writer) error {
	if len(args) != 1 {
		return exitErr(1, fmt.Errorf("target is required, for example deploy/checkout"))
	}
	cfg, err := loadConfig(cmd, f)
	if err != nil {
		return exitErr(1, err)
	}
	at, err := model.ParseAt(f.at, time.Now())
	if err != nil {
		return exitErr(1, err)
	}
	clients, err := kube.New(cfg.Context, cfg.Namespace)
	if err != nil {
		return exitErr(2, fmt.Errorf("could not reach the cluster: %s", kube.Short(err)))
	}
	res, err := RunWithClients(ctx, Request{
		Target:     args[0],
		Namespace:  cfg.Namespace,
		At:         at,
		Config:     cfg,
		Clients:    clients,
		Format:     cfg.Output,
		Explain:    f.explain,
		ShowValues: cfg.ShowValues,
		NoColor:    noColor(cfg, f, stdout),
		Sources:    cfg.Sources,
		GithubRepo: cfg.GithubRepo,
	})
	printWarnings(stderr, res.Warnings)
	if err != nil {
		return err
	}
	_, err = io.WriteString(stdout, res.Output)
	return err
}

func loadConfig(cmd *cobra.Command, f *flagSet) (config.Config, error) {
	cfg, err := config.Load(f.configPath)
	if err != nil {
		return cfg, err
	}
	if cmd.Flags().Changed("namespace") {
		cfg.Namespace = f.namespace
	}
	if cmd.Flags().Changed("context") {
		cfg.Context = f.context
	}
	if cmd.Flags().Changed("window") {
		cfg.Window = f.window
	}
	if cmd.Flags().Changed("after") {
		cfg.After = f.after
	}
	if cmd.Flags().Changed("sources") {
		cfg.Sources = f.sources
	}
	if cmd.Flags().Changed("min-score") {
		cfg.MinScore = f.minScore
	}
	if cmd.Flags().Changed("top") {
		cfg.Top = f.top
	}
	if cmd.Flags().Changed("output") {
		cfg.Output = f.output
	}
	if cmd.Flags().Changed("show-values") {
		cfg.ShowValues = f.showValues
	}
	if cmd.Flags().Changed("github-repo") {
		cfg.GithubRepo = f.githubRepo
	}
	if cmd.Flags().Changed("no-color") {
		cfg.NoColor = f.noColor
	}
	return cfg, cfg.Validate()
}

func noColor(cfg config.Config, f *flagSet, stdout io.Writer) bool {
	if cfg.NoColor || f.noColor || os.Getenv("NO_COLOR") != "" {
		return true
	}
	return !isTerminal(stdout)
}

func newSources(f *flagSet, stdout, stderr io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "sources",
		Short: "List sources and whether each one is usable",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(f.configPath)
			if err != nil {
				return exitErr(1, err)
			}
			if cmd.Flags().Changed("github-repo") {
				cfg.GithubRepo = f.githubRepo
			}
			clients, clientErr := kube.New(cfg.Context, cfg.Namespace)
			env := &source.Env{Clients: clients, GithubRepo: cfg.GithubRepo, GithubToken: githubToken()}
			if clientErr != nil {
				env.Clients = nil
				_, _ = fmt.Fprintf(stderr, "cluster: %s\n\n", kube.Short(clientErr))
			}
			tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
			if _, err := fmt.Fprintln(tw, "SOURCE\tAVAILABLE\tDETAIL"); err != nil {
				return err
			}
			for _, src := range builtin.Sources() {
				ok, why := src.Available(cmd.Context(), env)
				avail := "yes"
				if !ok {
					avail = "no"
				}
				if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\n", src.Name(), avail, why); err != nil {
					return err
				}
			}
			if err := tw.Flush(); err != nil {
				return err
			}
			return nil
		},
	}
}

func newRBAC(stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "rbac",
		Short: "Print the minimal read-only ClusterRole and Role",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := io.WriteString(stdout, deploy.RBAC)
			return err
		},
	}
}

func newVersion(stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := fmt.Fprintf(stdout, "kubesince %s (%s, %s)\n", Version, Commit, Date)
			return err
		},
	}
}

func newCompletion(stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:       "completion [bash|zsh|fish|powershell]",
		Short:     "Print a shell completion script",
		Args:      cobra.ExactArgs(1),
		ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
		RunE: func(cmd *cobra.Command, args []string) error {
			switch args[0] {
			case "bash":
				return cmd.Root().GenBashCompletion(stdout)
			case "zsh":
				return cmd.Root().GenZshCompletion(stdout)
			case "fish":
				return cmd.Root().GenFishCompletion(stdout, true)
			case "powershell":
				return cmd.Root().GenPowerShellCompletionWithDesc(stdout)
			default:
				return exitErr(1, fmt.Errorf("unknown shell %q", args[0]))
			}
		},
	}
}
