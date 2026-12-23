//go:build windows || darwin

package main

import (
	"context"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/stack"
)

// autostart starts the services the owner asked to start with the app.
func autostart(ctx context.Context, st *stack.Stack) {
	auto := st.Settings().Autostart
	for _, t := range catalog.All().Tools {
		if t.Service != nil && auto[t.Name] && st.Active(t.Name) != "" && !st.State(t).Running {
			st.Start(ctx, t)
		}
	}
}
