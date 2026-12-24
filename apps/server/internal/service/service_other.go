//go:build !windows && !linux

package service

import "context"

const notAdministrator = "Setting the server up needs an administrator."

func root() string { return "/var/lib/zeitboard" }

func setup(context.Context) error        { return ErrUnsupported }
func remove(context.Context, bool) error { return ErrUnsupported }

func actAsServer() error { return nil }
