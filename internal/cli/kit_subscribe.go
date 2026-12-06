package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// kitSubscribeCommand builds `kit subscribe <scope|item>...`, which records what this device
// receives. Files arrive on the next `kit sync`.
func kitSubscribeCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "subscribe <scope|item>...",
		Short: "choose scopes or items to receive on the next kit sync",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			app, err := get("kit subscribe", true)
			if err != nil {
				return err
			}
			return kitSubscribe(app, args)
		},
	}
}

// kitUnsubscribeCommand builds `kit unsubscribe <scope|item>...`. It never deletes installed files.
func kitUnsubscribeCommand(get func(cmd string, logging bool) (*App, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "unsubscribe <scope|item>...",
		Short: "stop receiving items (installed copies stay)",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			app, err := get("kit unsubscribe", true)
			if err != nil {
				return err
			}
			return kitUnsubscribe(app, args)
		},
	}
}

// kitSubscribe appends each name not already subscribed, in argument order, and saves.
// Save's validation rejects bad names and returns its error unchanged.
func kitSubscribe(app *App, names []string) error {
	c := app.Cfg
	var added []string
	for _, n := range names {
		if !slices.Contains(c.Kit.Subscribe, n) {
			c.Kit.Subscribe = append(c.Kit.Subscribe, n)
			added = append(added, n)
		}
	}
	if err := app.Save(c); err != nil {
		return err
	}
	if len(added) == 0 {
		_, _ = fmt.Fprintf(app.Stdout, "kit: already subscribed to %s\n", strings.Join(names, ", "))
		return nil
	}
	_, _ = fmt.Fprintf(app.Stdout, "kit: subscribed to %s; run nx-station kit sync to fetch\n", strings.Join(added, ", "))
	return nil
}

// kitUnsubscribe removes each name that is subscribed and saves. It never touches installed files.
func kitUnsubscribe(app *App, names []string) error {
	c := app.Cfg
	var removed []string
	for _, n := range names {
		if i := slices.Index(c.Kit.Subscribe, n); i >= 0 {
			c.Kit.Subscribe = slices.Delete(slices.Clone(c.Kit.Subscribe), i, i+1)
			removed = append(removed, n)
		}
	}
	if err := app.Save(c); err != nil {
		return err
	}
	if len(removed) == 0 {
		_, _ = fmt.Fprintf(app.Stdout, "kit: not subscribed to %s\n", strings.Join(names, ", "))
		return nil
	}
	_, _ = fmt.Fprintf(app.Stdout, "kit: unsubscribed from %s\n", strings.Join(removed, ", "))
	return nil
}
