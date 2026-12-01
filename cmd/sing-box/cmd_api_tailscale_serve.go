package main

import (
	"strconv"
	"strings"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"

	"github.com/spf13/cobra"
)

var commandAPITailscaleServe = &cobra.Command{
	Use:   "serve",
	Short: "Manage Tailscale Serve listeners",
}

var commandAPITailscaleServeList = &cobra.Command{
	Use:   "list",
	Short: "List Tailscale Serve rules",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return withTailscaleServeEndpoint(func(client daemon.TailscaleServeServiceClient, tag string) error {
			response, err := client.ListTailscaleServe(globalCtx, &daemon.ListTailscaleServeRequest{EndpointTag: tag})
			if err != nil {
				return err
			}
			table := tableWriter{
				header:       []string{"PROTOCOL", "PORT", "PATH", "TARGET"},
				emptyMessage: "no Tailscale Serve rules",
			}
			for _, rule := range response.GetRules() {
				table.addRow(tailscaleServeModeName(rule.GetMode()), F.ToString(rule.GetPort()), rule.GetPath(), rule.GetTarget())
			}
			table.flush()
			return nil
		})
	},
}

var commandAPITailscaleServeSet = &cobra.Command{
	Use:   "set <target>",
	Short: "Add or replace a Tailscale Serve rule",
	Example: "  sing-box api tailscale serve set --https 443 --path /app http://127.0.0.1:3000\n" +
		"  sing-box api tailscale serve set --tcp 2222 127.0.0.1:22",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		rule := &daemon.TailscaleServeRule{Path: commandAPITailscaleServeSetPath, Target: args[0]}
		for _, mode := range tailscaleServeModes {
			flagName := tailscaleServeModeName(mode)
			if cmd.Flags().Changed(flagName) {
				port, err := cmd.Flags().GetUint16(flagName)
				if err != nil {
					return err
				}
				if port == 0 {
					return E.New("Serve port must be between 1 and 65535")
				}
				rule.Mode, rule.Port = mode, uint32(port)
				break
			}
		}
		return withTailscaleServeEndpoint(func(client daemon.TailscaleServeServiceClient, tag string) error {
			_, err := client.SetTailscaleServe(globalCtx, &daemon.SetTailscaleServeRequest{EndpointTag: tag, Rule: rule})
			return err
		})
	},
}

var commandAPITailscaleServeRemove = &cobra.Command{
	Use:   "remove <port>",
	Short: "Remove a Tailscale Serve listener or one HTTP path",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		port, err := strconv.ParseUint(args[0], 10, 16)
		if err != nil || port == 0 {
			return E.New("Serve port must be between 1 and 65535")
		}
		if cmd.Flags().Changed("path") && commandAPITailscaleServeRemovePath == "" {
			return E.New("empty --path, specify a path or omit the flag to remove the listener")
		}
		return withTailscaleServeEndpoint(func(client daemon.TailscaleServeServiceClient, tag string) error {
			_, err := client.RemoveTailscaleServe(globalCtx, &daemon.RemoveTailscaleServeRequest{
				EndpointTag: tag,
				Port:        uint32(port),
				Path:        commandAPITailscaleServeRemovePath,
			})
			return err
		})
	},
}

var (
	commandAPITailscaleServeSetPath    string
	commandAPITailscaleServeRemovePath string
	tailscaleServeModes                = []daemon.TailscaleServeRule_Mode{
		daemon.TailscaleServeRule_HTTP, daemon.TailscaleServeRule_HTTPS,
		daemon.TailscaleServeRule_TCP, daemon.TailscaleServeRule_TLS_TERMINATED_TCP,
	}
)

func init() {
	commandAPITailscaleServe.PersistentFlags().StringVar(&commandAPITailscaleFlagEndpoint, "endpoint", "", commandAPITailscaleEndpointUsage)
	commandAPITailscale.AddCommand(commandAPITailscaleServe)
	commandAPITailscaleServe.AddCommand(commandAPITailscaleServeList, commandAPITailscaleServeSet, commandAPITailscaleServeRemove)
	var modeFlags []string
	for _, mode := range tailscaleServeModes {
		name := tailscaleServeModeName(mode)
		modeFlags = append(modeFlags, name)
		commandAPITailscaleServeSet.Flags().Uint16(name, 0, "Listen port for "+name)
	}
	commandAPITailscaleServeSet.MarkFlagsOneRequired(modeFlags...)
	commandAPITailscaleServeSet.MarkFlagsMutuallyExclusive(modeFlags...)
	commandAPITailscaleServeSet.Flags().StringVar(&commandAPITailscaleServeSetPath, "path", "", "HTTP mount path (default: /)")
	commandAPITailscaleServeRemove.Flags().StringVar(&commandAPITailscaleServeRemovePath, "path", "", "Remove only this HTTP path (default: remove the whole listener)")
}

func tailscaleServeModeName(mode daemon.TailscaleServeRule_Mode) string {
	return strings.ToLower(strings.ReplaceAll(mode.String(), "_", "-"))
}

func withTailscaleServeEndpoint(run func(daemon.TailscaleServeServiceClient, string) error) error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	tag, err := resolveTailscaleEndpointTag(client)
	if err != nil {
		return err
	}
	return run(daemon.NewTailscaleServeServiceClient(clientConn), tag)
}
