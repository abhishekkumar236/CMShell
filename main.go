// cmshell is a terminal text editor with VS Code's shortcuts and no modes.
//
//	cmshell                  an empty Untitled file
//	cmshell main.go a.yml    open files in tabs (a missing file opens empty: "New file")
//	cmshell .                open a folder in the file explorer
//	cmshell --version
//	cmshell --config path    use another settings file
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime/debug"

	tea "charm.land/bubbletea/v2"
	"github.com/abhishekkumar236/cmshell/internal/config"
	"github.com/abhishekkumar236/cmshell/internal/terminal"
)

// version is set when a release is built:
//
//	go build -ldflags "-X main.version=v1.0.0"
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	configPath := flag.String("config", "", "settings file to use instead of the usual one")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: cmshell [--config settings.json] [file ... | folder]")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("cmshell", currentVersion())
		return
	}

	if err := run(*configPath, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "cmshell:", err)
		os.Exit(1)
	}
}

func run(configPath string, args []string) error {
	if configPath == "" {
		configPath, _ = config.Path() // no config folder on this system: the defaults are used
	}
	cfg, cfgErr := config.Load(configPath) // a broken file still gives the defaults

	files, folder, err := splitArgs(args)
	if err != nil {
		return err
	}
	// Files that can't be opened (too big, no permission) are reported here, before
	// the screen starts.
	m, err := terminal.New(cfg, files, folder)
	if err != nil {
		return err
	}
	if cfgErr != nil {
		m.SetStatus("Settings ignored: "+cfgErr.Error(), true)
	}

	_, err = tea.NewProgram(m).Run()
	return err
}

// splitArgs sorts the command line into files and at most one folder.
func splitArgs(args []string) (files []string, folder string, err error) {
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err == nil && info.IsDir() {
			if folder != "" {
				return nil, "", errors.New("only one folder can be opened at a time")
			}
			folder = arg
			continue
		}
		files = append(files, arg) // a missing file is fine: it opens empty
	}
	return files, folder, nil
}

// currentVersion is the release version, or the module version `go install` records.
func currentVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}
