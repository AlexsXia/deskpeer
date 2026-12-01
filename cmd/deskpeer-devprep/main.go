package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	readyAddress = "127.0.0.1:47831"
	readyPath    = "/ready"
)

func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	root, err := findRepoRoot(".")
	if err != nil {
		return err
	}
	log.Printf("preparing DeskPeer development media")
	if err := prepare(root); err != nil {
		return err
	}

	listener, err := net.Listen("tcp", readyAddress)
	if err != nil {
		return fmt.Errorf("listen for the MyGo development gate: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc(readyPath, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	log.Printf("development media ready at http://%s%s", readyAddress, readyPath)
	return http.Serve(listener, mux)
}

func prepare(root string) error {
	command := exec.Command("go", "run", "./cmd/deskpeer-buildprep", "-targets", "native")
	command.Dir = root
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("prepare the development Agent and FFmpeg: %w", err)
	}
	return nil
}

func findRepoRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		data, readErr := os.ReadFile(filepath.Join(dir, "go.mod"))
		if readErr == nil && strings.Contains(string(data), "module syngnat.top/deskpeer") {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("run the development prep inside the DeskPeer repository")
		}
		dir = parent
	}
}
