// Command vpmtestctl — строгая проверка manifest и чтение его полей.
// Не исполняет содержимое manifest, не использует eval.
package main

import (
	"fmt"
	"os"

	"github.com/vvidomina/vpn-manager-openwrt/internal/testmanifest"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: vpmtestctl validate-manifest|get|files|dirs <manifest> [field]")
		return 2
	}
	cmd, path := args[0], args[1]
	m, err := testmanifest.Load(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 6
	}
	switch cmd {
	case "validate-manifest":
		return 0
	case "get":
		if len(args) != 3 {
			return 2
		}
		switch args[2] {
		case "build_id":
			fmt.Println(m.BuildID)
		case "build_sha256":
			fmt.Println(m.BuildSHA256)
		case "version":
			fmt.Println(m.Version)
		case "status":
			fmt.Println(m.Status)
		case "installed_at":
			fmt.Println(m.InstalledAt)
		default:
			fmt.Fprintln(os.Stderr, "unknown field")
			return 2
		}
		return 0
	case "files":
		for _, f := range m.Files {
			fmt.Printf("%s|%s|%d|%d|%s|%s|%s\n", f.Path, f.Mode, f.UID, f.GID, f.SHA256, f.Source, f.State)
		}
		return 0
	case "dirs":
		for _, d := range m.CreatedDirs {
			fmt.Println(d)
		}
		return 0
	case "set-status":
		if len(args) != 3 {
			return 2
		}
		m.Status = args[2]
		if err := testmanifest.Save(path, m); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 6
		}
		return 0
	case "set-file-state":
		if len(args) != 4 {
			return 2
		}
		found := false
		for i := range m.Files {
			if m.Files[i].Path == args[2] {
				m.Files[i].State = args[3]
				found = true
			}
		}
		if !found {
			fmt.Fprintln(os.Stderr, "path not found")
			return 6
		}
		if err := testmanifest.Save(path, m); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 6
		}
		return 0
	default:
		fmt.Fprintln(os.Stderr, "unknown command")
		return 2
	}
}
