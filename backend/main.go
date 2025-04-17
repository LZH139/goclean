package main

import (
	"github.com/pterm/pterm"
	"goclean/cleaner"
	"os"
)

func main() {
	// Configure pterm
	pterm.DisableDebugMessages()

	// Show application header
	pterm.DefaultHeader.WithBackgroundStyle(pterm.NewStyle(pterm.BgLightBlue)).WithMargin(10).Println("GoClean - File Management Utility")

	if len(os.Args) < 2 {
		pterm.Error.Println("Usage: cleaner <directory>")
		return
	}

	rootDir := os.Args[1]
	// Check if directory exists
	info, err := os.Stat(rootDir)
	if err != nil || !info.IsDir() {
		pterm.Error.Printf("%s is not a valid directory\n", rootDir)
		return
	}

	gc := cleaner.NewGoClean(rootDir)
	pterm.Info.Printf("Scanning directory: %s\n", rootDir)

	// Show file statistics
	gc.ShowFileStats()

	// Main menu
	gc.MainMenu()
}
