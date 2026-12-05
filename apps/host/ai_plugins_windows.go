//go:build windows

package main

import (
	"context"
	"time"
	"winone/internal/configjson"
	"winone/internal/host"
)

// Plugin mutations share the account-operation gate so an installation cannot
// replace code while a login is selecting its methods.
func (s *aiService) handlePlugins(r host.Request) host.Response {
	fail := func(err error) host.Response {
		return host.Response{ID: r.ID, Error: &host.RPCError{Code: "ai_plugin", Message: err.Error()}}
	}
	var input struct {
		Query string `json:"query"`
		Spec  string `json:"spec"`
	}
	if err := configjson.DecodeObject(r.Params, &input); err != nil {
		return fail(err)
	}
	runtime, err := s.magpieTranslator()
	if err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Minute)
	defer cancel()
	select {
	case s.accountGate <- struct{}{}:
		defer func() { <-s.accountGate }()
	case <-ctx.Done():
		return fail(ctx.Err())
	}
	output, err := runtime.Plugins(ctx, r.Method, input.Query, input.Spec)
	if err != nil {
		return fail(err)
	}
	return host.Response{ID: r.ID, Result: output}
}
