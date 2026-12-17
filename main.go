package main

//go:generate go tool -modfile=tools/goversioninfo/go.mod goversioninfo -platform-specific versioninfo.json

import (
	"os"
	"rancher-kubeconfig-updater/cmd"

	_ "github.com/joho/godotenv/autoload"
)

func main() {
	rootCmd := cmd.NewRootCmd()

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
