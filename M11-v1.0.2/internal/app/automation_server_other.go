//go:build !windows

package app

type automationServer struct{}

func (*app) startAutomation() {}
func (*app) stopAutomation()  {}
