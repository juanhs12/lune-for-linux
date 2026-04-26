// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package init

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"git.secluded.site/go-lunatask"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"git.secluded.site/lune/internal/client"
	"git.secluded.site/lune/internal/db"
	"git.secluded.site/lune/internal/ui"
)

const tokenValidationTimeout = 10 * time.Second

// handleKeyringError prints keyring error messages and returns a wrapped error.
func handleKeyringError(out io.Writer, err error) error {
	fmt.Fprintln(out, ui.Error.Render("Failed to access system keyring: "+err.Error()))
	fmt.Fprintln(out, "Please resolve the keyring issue and try again.")

	return fmt.Errorf("keyring access failed: %w", err)
}

func configureAccessToken(cmd *cobra.Command) error {
	out := cmd.OutOrStdout()

	hasToken, keyringErr := client.HasKeyringToken()
	if keyringErr != nil {
		return handleKeyringError(out, keyringErr)
	}

	if hasToken {
		shouldPrompt, err := handleExistingToken(out)
		if err != nil {
			return err
		}

		if !shouldPrompt {
			return nil
		}
	}

	return promptForToken(out)
}

// ensureAccessToken checks for a token in the keyring and prompts for one if
// missing or invalid. Used at the start of reconfigure mode so users copying
// config to a new device are immediately prompted for their token.
func ensureAccessToken(cmd *cobra.Command) error {
	out := cmd.OutOrStdout()

	hasToken, keyringErr := client.HasKeyringToken()
	if keyringErr != nil {
		return handleKeyringError(out, keyringErr)
	}

	if !hasToken {
		fmt.Fprintln(out, ui.Warning.Render("No access token found in system keyring."))

		return promptForToken(out)
	}

	existingToken, err := client.GetToken()
	if err != nil {
		return fmt.Errorf("reading access token from keyring: %w", err)
	}

	if err := validateWithSpinner(existingToken); err != nil {
		fmt.Fprintln(out, ui.Warning.Render("Existing access token failed validation: "+err.Error()))

		var replace bool

		confirmErr := huh.NewConfirm().
			Title("Would you like to provide a new access token?").
			Affirmative("Yes").
			Negative("No").
			Value(&replace).
			Run()
		if confirmErr != nil {
			if errors.Is(confirmErr, huh.ErrUserAborted) {
				return errQuit
			}

			return confirmErr
		}

		if replace {
			return promptForToken(out)
		}
	}

	return nil
}

func handleExistingToken(out io.Writer) (bool, error) {
	existingToken, err := client.GetToken()
	if err != nil {
		return false, fmt.Errorf("reading access token from keyring: %w", err)
	}

	fmt.Fprintln(out, "Access token found in system keyring.")

	if err := validateWithSpinner(existingToken); err != nil {
		fmt.Fprintln(out, ui.Warning.Render("Validation failed: "+err.Error()))
	} else {
		fmt.Fprintln(out, ui.Success.Render("✓ Authentication successful"))
	}

	var action string

	err = huh.NewSelect[string]().
		Title("Access token is already configured").
		Options(
			huh.NewOption("Keep existing token", "keep"),
			huh.NewOption("Replace with new token", "replace"),
			huh.NewOption("Delete from keyring", actionDelete),
		).
		Value(&action).
		Run()
	if err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return false, errQuit
		}

		return false, err
	}

	switch action {
	case "keep":
		return false, nil
	case actionDelete:
		if err := client.DeleteToken(); err != nil {
			return false, fmt.Errorf("deleting access token: %w", err)
		}

		fmt.Fprintln(out, ui.Success.Render("Access token removed from keyring."))

		return false, nil
	default:
		return true, nil
	}
}

func promptForToken(out io.Writer) error {
	fmt.Fprintln(out)
	fmt.Fprintln(out, "You can get your access token from:")
	fmt.Fprintln(out, "  Lunatask → Settings → Access Tokens")
	fmt.Fprintln(out)

	var token string

	for {
		err := huh.NewInput().
			Title("Lunatask Access Token").
			Description("Paste your access token (it will be stored securely in your system keyring).").
			EchoMode(huh.EchoModePassword).
			Value(&token).
			Validate(func(s string) error {
				if s == "" {
					return errTokenRequired
				}

				return nil
			}).
			Run()
		if err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				return errQuit
			}

			return err
		}

		if err := validateWithSpinner(token); err != nil {
			fmt.Fprintln(out, ui.Error.Render("✗ Authentication failed: "+err.Error()))
			fmt.Fprintln(out, "Please check your access token and try again.")
			fmt.Fprintln(out)

			token = ""

			continue
		}

		fmt.Fprintln(out, ui.Success.Render("✓ Authentication successful"))

		break
	}

	if err := client.SetToken(token); err != nil {
		return fmt.Errorf("saving access token to keyring: %w", err)
	}

	fmt.Fprintln(out, ui.Success.Render("Access token saved to system keyring."))

	return nil
}

func validateWithSpinner(token string) error {
	return ui.SpinVoid("Verifying access token…", func() error {
		return validateTokenWithPing(token)
	})
}

func validateTokenWithPing(token string) error {
	c := lunatask.NewClient(token, lunatask.UserAgent("lune/init"))

	ctx, cancel := context.WithTimeout(context.Background(), tokenValidationTimeout)
	defer cancel()

	_, err := c.Ping(ctx)

	return err
}

func runMasterPasswordStep(cmd *cobra.Command) wizardNav {
	var password string
	err := huh.NewInput().
		Title("Lunatask Master Password").
		Description("Optional: provide your master password to enable local database decryption (stored securely).").
		EchoMode(huh.EchoModePassword).
		Value(&password).
		Run()
	if err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return navQuit
		}
		return navNext // Continue anyway
	}

	if password != "" {
		if err := db.SetMasterPassword(password); err != nil {
			fmt.Fprintln(cmd.OutOrStdout(), ui.Error.Render("Failed to save master password: "+err.Error()))
		}
	}

	return navNext
}
