//go:build windows

package consent

import "context"

type windowsPrompter struct{}

func newPlatformPrompter() Prompter { return windowsPrompter{} }

func (windowsPrompter) Ask(context.Context, Request) (Decision, error) {
	return Decision{}, ErrDialogUnavailable
}
