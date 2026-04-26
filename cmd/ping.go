// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"fmt"

	"git.secluded.site/go-lunatask"
	"git.secluded.site/lune/internal/client"
	"git.secluded.site/lune/internal/ui"
	"github.com/spf13/cobra"
)

var pingCmd = &cobra.Command{
	Use:   "ping",
	Short: "Verify access token",
	RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}

		resp, err := ui.Spin("Verifying token…", func() (*lunatask.PingResponse, error) {
			return c.Ping(cmd.Context())
		})
		if err != nil {
			return err
		}

		fmt.Fprintln(cmd.OutOrStdout(), ui.Success.Render("✓ "+resp.Message))

		return nil
	},
}
