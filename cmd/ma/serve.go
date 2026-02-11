package main

import (
	"github.com/spf13/cobra"
)

func newServeCmd(app *App) *cobra.Command {
	var (
		port         int
		parallel     int
		sandboxImage string
		project      string
	)

	cmd := &cobra.Command{
		Use:           "serve",
		Short:         "Start webhook receiver for JIRA events",
		GroupID:       "infra",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			srv := &WebhookServer{
				App:          app,
				Port:         port,
				Parallel:     parallel,
				SandboxImage: sandboxImage,
				Project:      project,
			}
			return srv.Run(cmd.Context())
		},
	}

	cmd.Flags().IntVar(&port, "port", 8080, "HTTP listen port")
	cmd.Flags().IntVar(&parallel, "parallel", 1, "max concurrent tickets")
	cmd.Flags().StringVar(&sandboxImage, "sandbox-image", "", "override sandbox image")
	cmd.Flags().StringVar(&project, "project", "", "project name")

	return cmd
}
